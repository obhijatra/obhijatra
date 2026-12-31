// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.SyncState.Activity
import io.github.obhijatra.app.sync.device.each
import io.github.obhijatra.app.sync.device.ifRoom
import io.github.obhijatra.app.sync.device.isCode
import io.github.obhijatra.app.sync.device.isOwnFault
import io.github.obhijatra.app.sync.device.phone.Phone
import io.github.obhijatra.app.sync.device.vault.Meta
import io.github.obhijatra.app.sync.device.vault.Topic
import io.github.obhijatra.app.sync.device.vault.Vault
import kotlinx.coroutines.CancellationException

internal const val MINUTE = 60_000L
internal const val HOUR = 60 * MINUTE

/** While something waits, the connection is tried this often, and news are fetched this often. */
internal const val CHECK_EVERY_MS = 5 * MINUTE

/** Answers with which the server cuts off this device or its person. */
private val cutOff = arrayOf(Code.UNKNOWN_DEVICE, Code.DEVICE_REVOKED, Code.ACCOUNT_DISABLED)

/** Faults of news that end the whole exchange: nothing else would get through, or the store has been locked. */
private val nothingGoes = arrayOf(
    Code.LOCKED,
    Code.NO_CONNECTION,
    Code.LOCAL_NETWORK_CLOSED,
    Code.CERTIFICATE_REFUSED,
    Code.CERTIFICATE_UNKNOWN,
    Code.BUSY,
    Code.UNKNOWN_DEVICE,
    Code.BAD_SIGNATURE,
    Code.NONCE_EXPIRED
)

/** Says when news from the server are to be fetched. */
internal class NewsTimer(private val phone: Phone) {
    /** Every wish has a number, so that one which comes while news are being fetched is not lost. */
    private var asked = 1
    private var heard = 0
    private var nextAt = 0L

    /** Set while the server cannot give news, or this phone cannot deal with them. Records do not wait for that. */
    val pause = Pause(phone)

    val isWanted: Boolean get() = asked != heard
    val isDue: Boolean get() = pause.isOver && (isWanted || nextAt <= phone.elapsed())

    /** News are wanted, but not more often than every few minutes, unless it is [urgent]. */
    fun ask(urgent: Boolean = false) {
        if (urgent) {
            nextAt = 0
            pause.cut(byPerson = false)
        }
        if (nextAt <= phone.elapsed()) asked++
    }

    /** Fetches news with [work], after which they are not wanted for a while. If it throws, they are. */
    suspend fun fetch(work: suspend () -> Unit) {
        if (!isWanted) asked++
        val wish = asked
        work()
        pause.end()
        heard = wish
        if (asked == wish) nextAt = phone.elapsed() + CHECK_EVERY_MS
    }
}

/** What one exchange with the server has come to. */
internal class RoundOutcome(
    /** A large file is waiting for its next small piece. */
    val trickling: Boolean,
    /** Another exchange has something to do at once. */
    val again: Boolean,
    /** The newest fault that did not end the exchange. */
    val error: Throwable?
)

/** Exchanges with the server, in the order that brings the most over a connection that may break at any time. */
internal class SyncRound(
    private val x: Exchange,
    private val receipts: Receipts,
    private val troubled: Troubled,
    private val news: NewsTimer,
    /** Set while the server takes in no records. News and orders do not wait for that. */
    private val records: Pause,
    /** Set while the server cannot be told how this phone is doing. Nothing else waits for that. */
    private val reports: Pause,
    private val about: () -> ClientInfo,
    private val tell: (Activity) -> Unit,
    private val sending: (packages: Set<String>) -> Unit
) {
    private val vault = x.vault

    /** Set once the server has said that it does not accept this device. */
    private var refusal: DeviceError? = null

    /** False once the server has said that it takes in no more records now. */
    private var takesRecords = true

    /** It said so in this exchange, and because of this device. */
    private var isTurnedAway = false

    /** It said so in this exchange, and because of itself. */
    private var hasPaused = false

    /**
     * One exchange. A device that was cut off is still allowed to hand in finished records, and an order to wipe may
     * wait for it, so a refusal of one part does not end the rest. Nor does a server that has no room for records.
     * [manual] fetches news and checks in at any rate.
     */
    suspend fun run(manual: Boolean): RoundOutcome {
        refusal = null
        takesRecords = records.isOver
        isTurnedAway = false
        hasPaused = false
        val push = Push(x, receipts, sending) {
            x.progress()
            records.progress()
        }
        tell(Activity.SENDING)
        hand { push.contents() }

        // Records do not wait until the server can tell news again, or until this phone can take them in.
        val isNewsTime = manual || news.isDue
        val isNewsLast = isNewsTime && filesGoFirst(vault)
        if (isNewsTime && !isNewsLast) fetchNews()
        val welcome = refusal == null && vault.personRow().refused.isEmpty()

        tell(Activity.SENDING)
        hand { push.files(Cargo.SMALL_FILE) }
        // On a fair connection only one large file gets a piece at a time, so both ways take turns.
        val downFirst = x.pace.trickled == Way.UP
        var got = if (downFirst) receive(welcome) else null
        tell(Activity.SENDING)
        hand { push.files(Cargo.LARGE_FILE) }
        hand { if (push.leavesOut && (manual || isTimeForAll())) push.others() }
        val sent = push.outcome()
        if (takesRecords && sent.served) records.end()
        if (!downFirst) got = receive(welcome)
        // The form that names the file has probably changed since the last page.
        val outdated = got?.outdated == true
        if (outdated) news.ask(urgent = true)
        if (isNewsLast) fetchNews()

        // The office hears of records that have to wait here, too.
        if (manual || reports.isOver) accepted { ifRoom { report(manual || hasPaused || sent.settled > 0) } }
        refusal?.let {
            ifRoom { noteRefused(vault, it.code.key) }
            // Nothing is taken from this device at all, so there is no hurry.
            if (isTurnedAway) throw it
        }
        val fault = refusal ?: records.fault ?: news.pause.fault ?: reports.fault
        if (welcome && fault == null) ifRoom { vault.db.write { Meta.lastSync.put(it, vault.phone.now()) } }
        return RoundOutcome(
            trickling = got?.trickling == true || sent.trickling,
            // News that came last may have named files.
            again = sent.unblocked || outdated || isNewsLast,
            error = fault ?: sent.error ?: got?.error
        )
    }

    /** False if the server does not do this for a device that it has cut off. */
    private suspend fun accepted(work: suspend () -> Unit): Boolean = try {
        work()
        true
    } catch (e: DeviceError) {
        if (!e.isCode(Code.DEVICE_REVOKED, Code.ACCOUNT_DISABLED)) throw e
        refusal = e
        false
    }

    /** Hands in records for as long as the server takes any. */
    private suspend fun hand(work: suspend () -> Unit) {
        if (!takesRecords) return
        try {
            takesRecords = accepted(work)
            isTurnedAway = !takesRecords
        } catch (e: DeviceError) {
            if (!e.takesNone) throw e
            records.begin(e)
            takesRecords = false
            hasPaused = true
        }
    }

    /**
     * True once an hour, and after a fault, which is over only when the server has dealt with something. It is noted
     * before they are asked about, or a line that breaks in the middle would carry the same again and again.
     */
    private suspend fun isTimeForAll(): Boolean {
        val now = vault.phone.now()
        val last = vault.db.read { Meta.lastAskedAll.get(it) } ?: 0
        // A clock that was set back must not keep it silent.
        if (records.fault == null && now - last in 0..HOUR) return false
        ifRoom { vault.db.write { Meta.lastAskedAll.put(it, now) } }
        return true
    }

    /** Nothing else waits for the news, unless nothing else would get through either. */
    private suspend fun fetchNews() {
        tell(Activity.RECEIVING)
        try {
            news.fetch { accepted { hearNews() } }
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            if (e.isCode(*nothingGoes)) throw e
            news.pause.begin(e)
        }
    }

    /**
     * Fetches what changed on the server, and does what it asks. While the store is locked it only looks for orders.
     */
    private suspend fun hearNews() {
        val open = vault.unlocked.value
        var fault: DeviceError? = null
        val orders = try {
            if (open) pull(vault, x.client, ::newsArrived) else lookForOrders(vault, x.client)
        } catch (e: DeviceError) {
            if (!open || !e.isOwnFault) throw e
            // An order is obeyed also when nothing else of the news can be stored.
            fault = e
            lookForOrders(vault, x.client)
        }
        // The server answered, so whatever it had against this device is settled.
        ifRoom { noteRefused(vault, "") }
        if (wipeIfOrdered(vault)) return
        if (open && fault == null) {
            val steps = listOf<suspend () -> Unit>(
                { vault.records.noteReviews() },
                { vault.library.tidy() },
                { vault.rows.tidy() },
                { reform(vault) }
            )
            fault = each(steps) { step -> step() }
        }
        // Last, because one of the orders may lock the store.
        obey(vault, orders, about())
        fault?.let { throw it }
    }

    private fun newsArrived() {
        x.progress()
        news.pause.progress()
    }

    private suspend fun receive(welcome: Boolean): DownloadOutcome? {
        if (!welcome || !vault.unlocked.value) return null
        tell(Activity.RECEIVING)
        return download(x, troubled)
    }

    /** Checks in when there is something to tell, once an hour, and once more when that did not work. */
    private suspend fun report(news: Boolean) {
        val (told, last) = vault.db.read { Meta.reports.get(it).orEmpty() to (Meta.lastCheckIn.get(it) ?: 0) }
        // A clock that was set back must not keep it silent.
        val passed = vault.phone.now() - last
        if (!news && told.isEmpty() && reports.fault == null && passed in 0..HOUR) return
        try {
            checkIn(vault, x.client, about())
            reports.end()
        } catch (e: DeviceError) {
            // A server that can write nothing down takes no records either, but may still have news and orders.
            val waitsAlone = e.takesNone || e.concernsRequest
            // After a break everything waits, but this may be all that is left to do.
            if (waitsAlone || e.isCode(Code.NO_CONNECTION)) reports.begin(e)
            if (!waitsAlone) throw e
        }
    }
}

/** Notes why the server has cut off this device; "" for not at all. */
internal suspend fun noteRefused(vault: Vault, refused: String) {
    if (vault.personRow().refused == refused) return
    vault.changePerson { it.copy(refused = refused) }
    vault.changed(Topic.PEOPLE)
}

/** Notes it if the server has just cut off this device altogether. */
internal suspend fun noteCutOff(vault: Vault, e: DeviceError) {
    if (e.isCode(*cutOff)) noteRefused(vault, e.code.key)
}
