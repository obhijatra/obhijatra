// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.BackgroundResult
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.ErrorFacts
import io.github.obhijatra.app.sync.device.SyncState.Activity
import io.github.obhijatra.app.sync.device.deviceCode
import io.github.obhijatra.app.sync.device.ifRoom
import io.github.obhijatra.app.sync.device.isCode
import io.github.obhijatra.app.sync.device.stability.Connection
import io.github.obhijatra.app.sync.device.stability.Monitor
import io.github.obhijatra.app.sync.device.vault.Meta
import io.github.obhijatra.app.sync.device.vault.PackageBrief
import io.github.obhijatra.app.sync.device.vault.PackageRow
import io.github.obhijatra.app.sync.device.vault.PackageState
import io.github.obhijatra.app.sync.device.vault.Tables
import io.github.obhijatra.app.sync.device.vault.Vault
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/** The person asked to send now. */
internal class Wish(val overMobileData: Boolean)

/** What comes after a turn. */
internal class Plan(
    /** Milliseconds until there is something to do; [NEVER] if nothing is known. */
    val wait: Long,
    /** A large file is on its way in small pieces, of which the next may go after [wait]. */
    val trickling: Boolean = false,
    /** Nothing is left of a store that was only an outbox. */
    val isOver: Boolean = false
) {
    companion object {
        const val NEVER = Long.MAX_VALUE
    }
}

/** What waits to be done. */
private class Work(
    /** Packages whose turn it is, and whether they are in doubt. */
    val due: Map<String, Boolean>,
    /** Milliseconds until the next package that failed may be tried again. */
    val nextIn: Long,
    /** Anything at all: then the connection is checked now and then. */
    val waiting: Boolean
)

/** What keeps the app from its server although there is a network, and what only a person can change. */
private val barriers = certificateFaults + Code.LOCAL_NETWORK_CLOSED

/**
 * Decides what to do for one person, does it, and says when to look again. One turn at a time, whoever asks for it:
 * the loop of the open app, the person, or the phone's background work. Everything here runs on one thread at a
 * time. Times are those of [Phone.elapsed][io.github.obhijatra.app.sync.device.phone.Phone.elapsed], except those
 * stored with packages, which must outlive the app.
 */
internal class Turns(
    private val vault: Vault,
    private val client: Client,
    private val monitor: Monitor,
    private val state: StateKeeper,
    private val about: () -> ClientInfo
) {
    val news = NewsTimer(vault.phone)

    private val phone = vault.phone
    private val pace = Pace(phone::elapsed) { monitor.speed }
    private val troubled = Troubled()
    private val receipts = Receipts(vault)
    private val one = Mutex()

    /** False until this knows what was learned about the size of requests before the app started. */
    private var isRecalled = false

    private var checkAt = 0L
    private var purgeAt = 0L

    /** When it was last decided what to do. */
    private var turnedAt = 0L

    /** Set after a fault that ended a whole exchange. */
    private val everything = Pause(phone)

    /** Set while the server takes in no records. News and orders do not wait for that. */
    private val records = Pause(phone)

    /** Set while the server cannot be told how this phone is doing. Nothing else waits for that. */
    private val reports = Pause(phone)

    /**
     * Set after a question of [askForAuthorities] that brought nothing new: in a café whose network uses the address
     * of the office, it would never bring anything. Nothing else waits for that.
     */
    private val questions = Pause(phone)

    /** The network on which we were when we last heard of one. */
    private var network = phone.network.facts.value.id

    /** Finished records that the server does not have, when it was last decided what to do. */
    private var isUnsent = false

    /**
     * Nothing has been tried on this connection since somebody opened the app, since the phone reported another
     * network, or since a check did not get through.
     */
    private var isUntried = false

    /** What the last check came to. What was sent since may have shown the connection to be better. */
    private var found = Connection.CHECKING

    /** Packages that were due when we last looked, to tell new ones. */
    private var seen = emptyMap<String, Boolean>()

    /** Somebody has opened the app. That the phone starts it to work in the background is something else. */
    fun opened() {
        isUntried = true
        // Work in the background may have looked at the connection a moment ago, and its waits go on.
        checkAt = 0
        pace.opened()
    }

    /**
     * The phone may be on another network. If it is, the waits after failures end once a check has found it to be at
     * least fair: who comes back from a village without a line does not wait for hours at the office. A new guess of
     * the phone about the same network changes nothing.
     */
    fun moved() {
        monitor.refresh()
        checkAt = 0
        val here = phone.network.facts.value
        if (here.id == network) return
        network = here.id
        isUntried = true
        // On this network it may really be the server that answers.
        questions.cut(byPerson = false)
        forgetBarrier()
        pace.networkChanged()
    }

    /**
     * Asks only whether the server still takes something from this device, and what it orders. A person waits for the
     * answer, so this does not wait for its turn. The answer is noted with the person, and an order to wipe is carried
     * out. Returns the orders, for [obey]. Throws what else was wrong.
     */
    suspend fun ask(): List<Order> {
        followSite(vault, client)
        val orders = try {
            lookForOrders(vault, client).also { noteRefused(vault, "") }
        } catch (e: DeviceError) {
            noteCutOff(vault, e)
            throw e
        }
        if (vault.db.read { Meta.wipe.get(it) } != null) one.withLock { wipeIfOrdered(vault) }
        return orders
    }

    /** Carries out orders that [ask] has returned, unless a turn has done it meanwhile. */
    suspend fun obey(orders: List<Order>) {
        if (orders.isNotEmpty()) one.withLock { obey(vault, orders, about()) }
    }

    suspend fun take(wish: Wish? = null): Plan = one.withLock {
        val wasOpen = vault.unlocked.value
        val plan = try {
            work(wish)
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            failed(e, wasOpen)
        } finally {
            state.sending(emptySet())
            state.set {
                it.copy(
                    activity = Activity.IDLE,
                    nextTry = nextTry(),
                    clockSkewMs = client.clockSkew
                )
            }
        }
        noteSizes()
        state.read()
        plan
    }

    private suspend fun recallSizes() {
        if (isRecalled) return
        vault.db.read { Meta.sizes.get(it) }?.let { pace.recall(it, phone.now()) }
        isRecalled = true
    }

    private suspend fun noteSizes() {
        val learned = pace.learned(phone.now()) ?: return
        try {
            vault.db.write { Meta.sizes.put(it, learned) }
        } catch (_: DeviceError) {
            // The app that starts next learns it anew.
        }
    }

    /** When something that failed is tried again, in the time of the clock; 0 if nothing waits for that. */
    private fun nextTry(): Long {
        val waits = mutableListOf(everything, records)
        // While something waits to be sent, that news wait as well is no reason why it does.
        if (!isUnsent) waits += listOf(news.pause, reports)
        val left = waits.maxOf { it.until } - phone.elapsed()
        return if (left > 0) phone.now() + left else 0
    }

    /** What is still to be done that does not need the person. */
    suspend fun whatIsLeft(): BackgroundResult {
        val isOrdered = vault.db.read { Meta.wipe.get(it) } != null || hasReports()
        val waiting = waiting()
        return when {
            isOrdered -> BackgroundResult.LATER
            waiting.isEmpty() -> BackgroundResult.DONE
            holdsFiles(wish = null) && lackOnlyLargeFiles(waiting) -> BackgroundResult.NEEDS_WIFI
            else -> BackgroundResult.LATER
        }
    }

    /** True if the server has everything else of these packages, and need not be asked about any of them before. */
    private suspend fun lackOnlyLargeFiles(packages: List<PackageBrief>): Boolean {
        val instances = packages.map { it.instance }.toSet()
        // A correction follows what it corrects, so it waits for the same.
        val first = packages.filter { it.replaces !in instances }
        return vault.db.read { tx ->
            first.none { it.inDoubt } && first.all { p ->
                Tables.outbox.get(tx, p.id)?.parts.orEmpty().withIndex().all { (i, part) ->
                    part.have == part.size || (i > 0 && cargoOf(part.size) == Cargo.LARGE_FILE)
                }
            }
        }
    }

    private suspend fun work(wish: Wish?): Plan {
        val manual = wish != null
        turnedAt = phone.elapsed()
        recallSizes()
        if (manual) startAfresh(byPerson = true)
        wipeIfOrdered(vault)
        if (isOver()) return Plan(Plan.NEVER, isOver = true)
        // Copies of sent records go when their time has come, whether there is a connection or not.
        if (purgeAt <= phone.elapsed()) {
            purgeAt = phone.elapsed() + HOUR
            ifRoom { vault.records.purge() }
        }

        val work = look()
        if (!manual && !work.waiting) return Plan(reports.wait)
        // Nothing goes by itself over a connection that broke until a check has got through.
        val isBreakOver =
            everything.isOver && everything.fault?.isCode(Code.NO_CONNECTION, Code.CERTIFICATE_UNKNOWN) == true
        // A record that was finished a moment ago does not wait for the next regular check, nor what waited for that.
        if (isNew(work.due) || isBreakOver) checkAt = 0
        if (manual || checkAt <= phone.elapsed()) check()

        // Checked first, because a connection that turns good ends the wait after failures.
        if (!manual && !everything.isOver) return Plan(waitUntil(minOf(everything.until, checkAt)))
        val conditions = suspend {
            // Asked before every piece, so what the last one has taught is not lost if the app is ended in the middle.
            noteSizes()
            conditions(wish)
        }
        // When the wait of a record ends the connection is looked at again, as for one that was just finished.
        if (allowed(Cargo.DATA, conditions()) == Leave.NO) return Plan(minOf(waitUntil(checkAt), work.nextIn))
        val trickling = exchange(conditions, manual)
        everything.end()
        if (isOver()) return Plan(Plan.NEVER, isOver = true)

        val left = look()
        return when {
            !left.waiting -> Plan(reports.wait)
            isNew(left.due) -> Plan(0)
            trickling -> Plan(minOf(pace.trickleWait, left.nextIn), trickling = true)
            else -> Plan(minOf(waitUntil(checkAt), left.nextIn, listOf(records, news.pause, reports).minOf { it.wait }))
        }
    }

    /** Sends and receives until nothing new comes of it. True if a large file is on its way in small pieces. */
    private suspend fun exchange(conditions: suspend () -> Conditions, manual: Boolean): Boolean {
        val round = SyncRound(
            Exchange(vault, client, pace, everything::progress, conditions, ::noteSizes),
            receipts,
            troubled,
            news,
            records,
            reports,
            about,
            tell = { activity -> state.set { it.copy(activity = activity) } },
            sending = state::sending
        )
        var last = round.run(manual)
        while (last.again) last = round.run(manual = false)
        state.set { it.copy(error = last.error?.deviceCode) }
        return last.trickling
    }

    private suspend fun check() = coroutineScope {
        state.set { it.copy(activity = Activity.CHECKING) }
        // Before the check, so that a move to another network in the middle of it asks for another one.
        checkAt = phone.elapsed() + CHECK_EVERY_MS
        val following = async { followSite(vault, client) }
        val known = vault.personRow().office.authorities
        var now = monitor.check()
        val followed = following.await()
        if (followed == Followed.DONE && now != Connection.GOOD) {
            // What was found out about the old address says nothing about the new one.
            monitor.giveAnotherChance()
            now = monitor.check()
        }
        // Somebody else at the site may have learned of new authorities in the middle of it.
        val isLate = now != Connection.GOOD && vault.personRow().office.authorities != known
        if (isLate || (!monitor.gotThrough && learnsMore(followed))) {
            followSite(vault, client)
            // The line was never at fault. Counted against it, these refusals would hold everything up for ten minutes.
            monitor.giveAnotherChance()
            now = monitor.check()
        }
        if (!monitor.gotThrough) {
            isUntried = true
            client.barrier()?.let { stopAt(it) }
        }
        forgetBarrier()
        val isBetter = when (now) {
            // It may have been good already when somebody opened the app.
            Connection.GOOD -> isUntried || found != Connection.GOOD

            Connection.FAIR -> isUntried

            else -> false
        }
        found = now
        if (isBetter) startAfresh(byPerson = false)
    }

    /**
     * True if the site has named authorities that this phone did not know. Asks whoever answers without a certificate
     * that fits, at the server's address and, if it was [followed] to there, at the one that it has announced: nobody
     * may be left at the old one who could say so. At most once for every check.
     */
    private suspend fun learnsMore(followed: Followed): Boolean {
        val strangers = listOfNotNull(
            client.url.takeIf { client.barrier() == Code.CERTIFICATE_UNKNOWN },
            vault.personRow().movedTo.takeIf { followed == Followed.CERTIFICATE_UNKNOWN }
        )
        if (strangers.isEmpty() || !questions.isOver) return false
        // Before the question, so that a fault in the middle of it ends in a pause as well.
        questions.begin(DeviceError(Code.CERTIFICATE_UNKNOWN))
        return strangers.any { askForAuthorities(vault, it) }.also { if (it) questions.end() }
    }

    /** Nothing is wrong with the line itself, so what the check has seen of it is worth nothing. */
    private fun stopAt(barrier: Code): Nothing {
        monitor.giveAnotherChance()
        throw DeviceError(barrier, ErrorFacts(status = 0))
    }

    /** Other faults stay on the screen until something has got through; these are known to be over. */
    private fun forgetBarrier() = state.set { if (it.error in barriers) it.copy(error = null) else it }

    /** Asked before every piece: the network and the rule may both change in the middle of a file. */
    private suspend fun conditions(wish: Wish?): Conditions {
        val holdFiles = holdsFiles(wish)
        return Conditions(monitor.refresh(), manual = wish != null, holdFiles)
    }

    /** True if large files wait for another network than this one. */
    private suspend fun holdsFiles(wish: Wish?): Boolean = wish?.overMobileData != true && vault.holdsLargeFiles()

    /** Packages that go by themselves, now or later. */
    private suspend fun waiting(): List<PackageBrief> =
        vault.ledger().packages.values.filter { it.state == PackageState.WAITING && it.auto }

    private suspend fun look(): Work {
        val now = phone.now()
        isUnsent = vault.ledger().packages.values.any { it.isUnsent }
        val packages = waiting()
        val (due, later) = packages.partition { isDue(it.nextAt, now) }
        val files = if (vault.unlocked.value) vault.library.missingFiles().size else 0
        return Work(
            due = due.associate { it.id to it.inDoubt },
            nextIn = later.minOfOrNull { it.nextAt - now } ?: Plan.NEVER,
            waiting = news.isWanted || packages.isNotEmpty() || files > 0 || hasReports() ||
                // While that waits, it alone is no reason to look at the connection every few minutes.
                (reports.fault != null && reports.isOver)
        )
    }

    private suspend fun hasReports() = vault.db.read { Meta.reports.get(it) }.orEmpty().isNotEmpty()

    /** True if a package has become due, or has come into doubt, since the last time this was asked. */
    private fun isNew(due: Map<String, Boolean>): Boolean {
        val fresh = due.any { (id, inDoubt) -> id !in seen || (inDoubt && seen[id] == false) }
        seen = due
        return fresh
    }

    /** Forgets earlier failures: the person asked, or the connection has become good or is untried. */
    private suspend fun startAfresh(byPerson: Boolean) {
        isUntried = false
        listOf(everything, records, news.pause, reports, questions).forEach { it.cut(byPerson) }
        troubled.clear()
        val held = vault.ledger().packages.values.filter { it.nextAt > 0 || it.isUnreadable }.ifEmpty { return }
        val device = vault.personRow().device
        ifRoom {
            vault.db.write { tx ->
                held.mapNotNull { Tables.outbox.get(tx, it.id) }.forEach { Tables.outbox.put(tx, it.afresh(device)) }
            }
        }
    }

    private val PackageBrief.isUnreadable get() = state == PackageState.ATTENTION && reason == UNREADABLE

    private fun PackageRow.afresh(device: String): PackageRow {
        val again = copy(attempts = 0, nextAt = 0)
        // The storage may have been out of reach for a time, so its bytes get another chance.
        val isUnreadable = state == PackageState.ATTENTION && reason == UNREADABLE && this.device == device
        return if (isUnreadable) again.copy(state = PackageState.WAITING, reason = "") else again
    }

    private suspend fun failed(e: Exception, wasOpen: Boolean): Plan {
        // The store was locked half-way. What needs it waits for the next unlock, the rest goes on.
        if (e.isCode(Code.LOCKED) && wasOpen && !vault.unlocked.value) return Plan(0)
        everything.begin(e)
        state.set { it.copy(error = e.deviceCode) }
        if (e is DeviceError) {
            try {
                noteCutOff(vault, e)
            } catch (_: DeviceError) {
                // If this cannot be stored now, the next refusal tries again.
            }
        }
        // Checks go on during the wait, and one that became due meanwhile is made now. Without a plan it did not come to
        // one: what is wrong is on this phone.
        val until = everything.until
        return Plan(waitUntil(if (checkAt > turnedAt) minOf(until, checkAt) else until))
    }

    /** True for a store that was only an outbox and has handed in everything, its reports as well. */
    private suspend fun isOver(): Boolean =
        vault.personRow().wrapping == null && !hasReports() && vault.db.read { Tables.outbox.count(it) } == 0L

    private fun waitUntil(elapsed: Long) = maxOf(0, elapsed - phone.elapsed())
}
