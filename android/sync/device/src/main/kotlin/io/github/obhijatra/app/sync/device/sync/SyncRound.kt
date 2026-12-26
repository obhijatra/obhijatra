// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.SyncState.Activity
import io.github.obhijatra.app.sync.device.isCode
import io.github.obhijatra.app.sync.device.vault.Meta
import io.github.obhijatra.app.sync.device.vault.Topic
import io.github.obhijatra.app.sync.device.vault.Vault

internal const val MINUTE = 60_000L
internal const val HOUR = 60 * MINUTE

/** While something waits, the connection is tried this often, and news are fetched this often. */
internal const val CHECK_EVERY_MS = 5 * MINUTE

/** Answers with which the server cuts off this device or its person. */
private val cutOff = arrayOf(Code.UNKNOWN_DEVICE, Code.DEVICE_REVOKED, Code.ACCOUNT_DISABLED)

/** Says when news from the server are to be fetched. */
internal class NewsTimer(private val elapsed: () -> Long) {
    /** Every wish has a number, so that one which comes while news are being fetched is not lost. */
    private var asked = 1
    private var heard = 0
    private var nextAt = 0L

    val isWanted: Boolean get() = asked != heard
    val isDue: Boolean get() = isWanted || nextAt <= elapsed()

    /** News are wanted, but not more often than every few minutes, unless it is [urgent]. */
    fun ask(urgent: Boolean = false) {
        if (urgent) nextAt = 0
        if (nextAt <= elapsed()) asked++
    }

    /** Fetches news with [work], after which they are not wanted for a while, unless it throws. */
    suspend fun fetch(work: suspend () -> Unit) {
        val wish = asked
        work()
        heard = wish
        if (asked == wish) nextAt = elapsed() + CHECK_EVERY_MS
    }
}

/** What one exchange with the server has come to. */
internal class RoundOutcome(
    /** A large file is waiting for its next small piece. */
    val trickling: Boolean,
    /** Another exchange has something to do at once. */
    val again: Boolean,
    /** The newest fault that did not end the exchange. */
    val error: DeviceError?
)

/** Exchanges with the server, in the order that brings the most over a connection that may break at any time. */
internal class SyncRound(
    private val x: Exchange,
    private val troubled: Troubled,
    private val news: NewsTimer,
    private val about: () -> ClientInfo,
    private val tell: (Activity) -> Unit,
    private val sending: (packages: Set<String>) -> Unit
) {
    private val vault = x.vault

    /** Set once the server has said that it does not accept this device. */
    private var refusal: DeviceError? = null

    /**
     * One exchange. A device that was cut off is still allowed to hand in finished records, and an order to wipe may
     * wait for it, so a refusal of one part does not end the rest. [manual] fetches news and checks in at any rate.
     */
    suspend fun run(manual: Boolean): RoundOutcome {
        refusal = null
        val push = Push(x, sending)
        tell(Activity.SENDING)
        val takesRecords = accepted { push.contents() }

        // Records do not wait until the server can tell news again.
        val noNews = if (manual || news.isDue) fetchNews() else null
        val welcome = refusal == null && vault.personRow().refused.isEmpty()

        tell(Activity.SENDING)
        var sent = if (takesRecords) push.files(Cargo.SMALL_FILE) else PushOutcome()
        // On a fair connection only one large file gets a piece at a time, so both ways take turns.
        val downFirst = x.pace.trickled == Way.UP
        var got = if (downFirst) receive(welcome) else null
        tell(Activity.SENDING)
        if (takesRecords) sent = push.files(Cargo.LARGE_FILE)
        if (!downFirst) got = receive(welcome)
        // The form that names the file has probably changed since the last page.
        val outdated = got?.outdated == true
        if (outdated) news.ask(urgent = true)
        noNews?.let { throw it }

        accepted { report(manual || sent.settled > 0) }
        refusal?.let { noteRefused(vault, it.code.key) }
        // Nothing is taken from this device at all, so there is no hurry.
        refusal?.let { if (!takesRecords) throw it }
        if (welcome) vault.db.write { Meta.lastSync.put(it, vault.phone.now()) }
        return RoundOutcome(
            trickling = got?.trickling == true || sent.trickling,
            again = sent.unblocked || outdated,
            error = refusal ?: sent.error ?: got?.error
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

    /** Gives back a fault that concerns only the news. */
    private suspend fun fetchNews(): DeviceError? {
        tell(Activity.RECEIVING)
        return try {
            news.fetch { accepted { hearNews() } }
            null
        } catch (e: DeviceError) {
            if (!e.isCode(Code.SERVER_ERROR, Code.BAD_PAGE, Code.REFUSED)) throw e
            e
        }
    }

    /**
     * Fetches what changed on the server, and does what it asks. While the store is locked it only looks for orders.
     */
    private suspend fun hearNews() {
        val open = vault.unlocked.value
        val orders = if (open) pull(vault, x.client) else lookForOrders(vault, x.client)
        // The server answered, so whatever it had against this device is settled.
        noteRefused(vault, "")
        if (wipeIfOrdered(vault)) return
        if (open) {
            vault.records.noteReviews()
            vault.library.tidy()
            vault.rows.tidy()
            reform(vault)
        }
        // Last, because one of the orders may lock the store.
        obey(vault, orders, about())
    }

    private suspend fun receive(welcome: Boolean): DownloadOutcome? {
        if (!welcome || !vault.unlocked.value) return null
        tell(Activity.RECEIVING)
        return download(x, troubled)
    }

    /** Checks in when there is something to tell, and once an hour. */
    private suspend fun report(news: Boolean) {
        val (reports, last) = vault.db.read { Meta.reports.get(it).orEmpty() to (Meta.lastCheckIn.get(it) ?: 0) }
        // A clock that was set back must not keep it silent.
        val passed = vault.phone.now() - last
        if (news || reports.isNotEmpty() || passed !in 0..HOUR) checkIn(vault, x.client, about())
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
