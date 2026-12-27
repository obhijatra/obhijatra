// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.SyncState.Activity
import io.github.obhijatra.app.sync.device.deviceCode
import io.github.obhijatra.app.sync.device.isCode
import io.github.obhijatra.app.sync.device.stability.Connection
import io.github.obhijatra.app.sync.device.stability.Monitor
import io.github.obhijatra.app.sync.device.vault.Meta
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
    /** Packages whose turn it is. */
    val due: Set<String>,
    /** Milliseconds until the next package that failed may be tried again. */
    val nextIn: Long,
    /** Anything at all: then the connection is checked now and then. */
    val waiting: Boolean
)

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
    val news = NewsTimer(vault.phone::elapsed)

    private val phone = vault.phone
    private val pace = Pace(phone::elapsed) { monitor.speed }
    private val troubled = Troubled()
    private val one = Mutex()

    private var checkAt = 0L
    private var purgeAt = 0L

    /** Failures in a row of whole exchanges, and when the next may begin. */
    private var failures = 0
    private var resumeAt = 0L

    /** The last of them was the fault of the connection. */
    private var lineBroke = false

    /** Until then the server itself asked to be left alone. Only the person may ask it earlier. */
    private var askedToWait = 0L

    /** Packages that were due when we last looked, to tell new ones. */
    private var seen = emptySet<String>()

    /**
     * The phone is on another network, or may be. What was known of the connection counts no longer: who comes back
     * from a village without a line does not wait for hours at the office.
     */
    fun moved() {
        monitor.refresh()
        checkAt = 0
        if (!lineBroke) return
        failures = 0
        resumeAt = askedToWait
    }

    /**
     * Asks only whether the server still takes something from this device, and whether it has an order to wipe it. A
     * person waits for the answer, so this does not wait for its turn. The answer is noted with the person. Throws
     * what else was wrong.
     */
    suspend fun ask() {
        followSite(vault, client)
        try {
            lookForOrders(vault, client)
            noteRefused(vault, "")
        } catch (e: DeviceError) {
            noteCutOff(vault, e)
            throw e
        }
        if (vault.db.read { Meta.wipe.get(it) } != null) one.withLock { wipeIfOrdered(vault) }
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
            val left = resumeAt - phone.elapsed()
            state.set {
                it.copy(
                    activity = Activity.IDLE,
                    nextTry = if (left > 0) phone.now() + left else 0,
                    clockSkewMs = client.clockSkew
                )
            }
        }
        state.read()
        plan
    }

    /** True if something is still to be done that does not need the person. */
    suspend fun isAnythingLeft(): Boolean {
        val wipe = vault.db.read { Meta.wipe.get(it) } != null
        return wipe || look().run { nextIn < Plan.NEVER || due.isNotEmpty() } || hasReports()
    }

    private suspend fun work(wish: Wish?): Plan {
        val manual = wish != null
        if (manual) startAfresh(byPerson = true)
        wipeIfOrdered(vault)
        if (isOver()) return Plan(Plan.NEVER, isOver = true)
        // Copies of sent records go when their time has come, whether there is a connection or not.
        if (purgeAt <= phone.elapsed()) {
            vault.records.purge()
            purgeAt = phone.elapsed() + HOUR
        }

        val work = look()
        if (!manual && !work.waiting) return Plan(Plan.NEVER)
        // A record that was finished a moment ago does not wait for the next regular check.
        if (isNew(work.due)) checkAt = 0
        if (manual || checkAt <= phone.elapsed()) check()

        // Checked first, because a connection that turns good ends the wait after failures.
        if (!manual && resumeAt > phone.elapsed()) return Plan(waitUntil(minOf(resumeAt, checkAt)))
        val conditions = conditions(wish)
        if (allowed(Cargo.DATA, conditions()) == Leave.NO) return Plan(waitUntil(checkAt))
        val trickling = exchange(conditions, manual)
        failures = 0
        resumeAt = 0
        askedToWait = 0
        if (isOver()) return Plan(Plan.NEVER, isOver = true)

        val left = look()
        return when {
            !left.waiting -> Plan(Plan.NEVER)
            isNew(left.due) -> Plan(0)
            trickling -> Plan(minOf(pace.trickleWait, left.nextIn), trickling = true)
            else -> Plan(minOf(waitUntil(checkAt), left.nextIn))
        }
    }

    /** Sends and receives until nothing new comes of it. True if a large file is on its way in small pieces. */
    private suspend fun exchange(conditions: () -> Conditions, manual: Boolean): Boolean {
        val round = SyncRound(
            Exchange(vault, client, pace, conditions),
            troubled,
            news,
            about,
            tell = { activity -> state.set { it.copy(activity = activity) } },
            sending = state::sending
        )
        var last = round.run(manual)
        while (last.again) last = round.run(manual = false)
        state.set { it.copy(error = last.error?.code) }
        return last.trickling
    }

    private suspend fun check() = coroutineScope {
        state.set { it.copy(activity = Activity.CHECKING) }
        val before = monitor.connection.value
        // Before the check, so that a move to another network in the middle of it asks for another one.
        checkAt = phone.elapsed() + CHECK_EVERY_MS
        val following = async { followSite(vault, client) }
        var now = monitor.check()
        // What was found out about the old address says nothing about the new one.
        if (following.await() && now != Connection.GOOD) now = monitor.check()
        if (now == Connection.GOOD && before != Connection.GOOD) startAfresh(byPerson = false)
    }

    private suspend fun conditions(wish: Wish?): () -> Conditions {
        val needWifi = vault.db.read { Meta.rules.get(it)?.wifiOnly == true || Meta.wifiOnly.get(it) == true }
        return {
            val metered = phone.network.facts.value.metered && wish?.overMobileData != true
            Conditions(monitor.refresh(), manual = wish != null, holdFiles = metered && needWifi)
        }
    }

    private suspend fun look(): Work {
        val now = phone.now()
        val packages = vault.ledger().packages.values.filter { it.state == PackageState.WAITING && it.auto }
        val (due, later) = packages.partition { isDue(it.nextAt, now) }
        val files = if (vault.unlocked.value) vault.library.missingFiles().size else 0
        return Work(
            due = due.map { it.id }.toSet(),
            nextIn = later.minOfOrNull { it.nextAt - now } ?: Plan.NEVER,
            waiting = news.isWanted || packages.isNotEmpty() || files > 0 || hasReports()
        )
    }

    private suspend fun hasReports() = vault.db.read { Meta.reports.get(it) }.orEmpty().isNotEmpty()

    /** True if a package has become due since the last time this was asked. */
    private fun isNew(due: Set<String>): Boolean {
        val fresh = due.any { it !in seen }
        seen = due
        return fresh
    }

    /** Forgets earlier failures: the person asked, or the connection has become good. */
    private suspend fun startAfresh(byPerson: Boolean) {
        if (byPerson) askedToWait = 0
        failures = 0
        resumeAt = askedToWait
        troubled.clear()
        val held = vault.ledger().packages.values.filter { it.nextAt > 0 }.ifEmpty { return }
        vault.db.write { tx ->
            for ((id) in held) {
                Tables.outbox.get(tx, id)?.let { Tables.outbox.put(tx, it.copy(attempts = 0, nextAt = 0)) }
            }
        }
    }

    private suspend fun failed(e: Exception, wasOpen: Boolean): Plan {
        // The store was locked half-way. What needs it waits for the next unlock, the rest goes on.
        if (e.isCode(Code.LOCKED) && wasOpen && !vault.unlocked.value) return Plan(0)
        val waitMs = (e as? DeviceError)?.facts?.waitMs ?: 0
        val now = phone.elapsed()
        failures++
        lineBroke = e.isCode(Code.NO_CONNECTION)
        resumeAt = now + waitAfter(failures, phone.random(), waitMs)
        if (waitMs > 0) askedToWait = resumeAt
        state.set { it.copy(error = e.deviceCode) }
        if (e is DeviceError) {
            try {
                noteCutOff(vault, e)
            } catch (_: DeviceError) {
                // If this cannot be stored now, the next refusal tries again.
            }
        }
        // The check may find that the connection has become good.
        return Plan(waitUntil(if (checkAt > now) minOf(resumeAt, checkAt) else resumeAt))
    }

    /** True for a store that was only an outbox and has handed in everything, its reports as well. */
    private suspend fun isOver(): Boolean =
        vault.personRow().wrapping == null && !hasReports() && vault.db.read { Tables.outbox.count(it) } == 0L

    private fun waitUntil(elapsed: Long) = maxOf(0, elapsed - phone.elapsed())
}
