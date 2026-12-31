// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code.LOCKED
import io.github.obhijatra.app.sync.device.DeviceError.Code.OPEN_ELSEWHERE
import io.github.obhijatra.app.sync.device.each
import io.github.obhijatra.app.sync.device.ifRoom
import io.github.obhijatra.app.sync.device.isCode
import io.github.obhijatra.app.sync.device.isOwnFault
import io.github.obhijatra.app.sync.device.vault.Meta
import io.github.obhijatra.app.sync.device.vault.OwnChange
import io.github.obhijatra.app.sync.device.vault.PackageState
import io.github.obhijatra.app.sync.device.vault.RecordRow
import io.github.obhijatra.app.sync.device.vault.RecordState
import io.github.obhijatra.app.sync.device.vault.Tables
import io.github.obhijatra.app.sync.device.vault.Topic
import io.github.obhijatra.app.sync.device.vault.Vault

// Drafts, records that were sent and changes of lists go from the store of an earlier enrolment into that of a later
// one, once the person has given the old PIN (contracts/osp-v1.md, section 2). Each is encrypted anew with the key of
// the later store, so both have to be open. As in Adopt.kt, everything may be broken off and is then done again.

/** Far more versions or records than any phone makes: what was moved lies below what is made later. */
private const val BELOW = 1_000_000_000L

/** Throws unless both stores are open. */
internal fun needOpen(vararg vaults: Vault) {
    if (vaults.any { !it.unlocked.value }) throw DeviceError(LOCKED)
}

/** Carries what one store holds over into another. */
internal class Move(
    private val from: Vault,
    private val to: Vault,
    /**
     * Not null when the server does not know the old device: it was set up again from a backup, and may have lost
     * what was sent. So that is sent once more.
     */
    private val restored: ClientInfo?
) {
    /**
     * Moves everything but packages that are still waiting. Throws at the end if something had to stay: OPEN_ELSEWHERE
     * for a draft that is open on a screen, or the fault of one that cannot be read or for which there is no room.
     * [onProgress] hears of the records moved so far and in all.
     */
    suspend fun contents(onProgress: OnProgress) {
        moveChanges()
        // Those that are sent once more go in the order in which they were made: a correction after its record.
        val ids = from.db.read { Tables.records.all(it) }.sortedBy { it.finalAt }.map { it.id }
        var stayed: DeviceError? = null
        ids.forEachIndexed { i, id ->
            try {
                moveRecord(id)
            } catch (e: DeviceError) {
                if (!e.isOwnFault && !e.isCode(OPEN_ELSEWHERE)) throw e
                stayed = stayed ?: e
            }
            onProgress(i + 1L, ids.size.toLong())
        }
        // Those that were refused need a person, who from now on works with the later store.
        val refused = from.ledger().packages.values.filter { it.state == PackageState.ATTENTION }
        val left = each(from.packages(refused)) { movePackage(from, to, it) }
        startPullAgain()
        // The receipt of a record may have come while it moved, and its form may want no copy kept.
        ifRoom { to.records.purge() }
        from.changed(Topic.RECORDS, Topic.ROWS)
        to.changed(Topic.RECORDS, Topic.OUTBOX, Topic.ROWS, Topic.FORMS)
        (stayed ?: left)?.let { throw it }
    }

    private suspend fun moveRecord(id: String) {
        val state = from.records.row(id)?.state ?: return
        val held = if (state == RecordState.DRAFT) from.records.hold(id) else null
        try {
            // First, so that a receipt which comes in the middle of this waits for passOn().
            noteHolder(id)
            val row = from.records.row(id) ?: return
            val receivedIn = nextPull()
            to.writing.write {
                to.records.take(from.records, row, order = { it - BELOW }) { afterMove(it, receivedIn) }
            }
            moveKept(id)
            settleHere(id)
            if (restored != null && !row.gone) sendLost(id, restored)
            from.records.drop(listOf(id))
        } finally {
            held?.close()
        }
    }

    /**
     * Sends a record once more that went to the server before that was set up again. The order to send everything
     * again may have come before this record was here.
     */
    private suspend fun sendLost(id: String, client: ClientInfo) {
        val row = to.records.row(id) ?: return
        if (row.state != RecordState.SENT || row.sentBy == to.personRow().device) return
        val kept = to.db.read { Tables.kept.by(it, "record", id) }.firstOrNull()
        sendOnceMore(to, row, kept, client)
    }

    /** What changes about a record when another device ID looks after it. */
    private fun afterMove(row: RecordRow, receivedIn: Long): RecordRow = when {
        row.state != RecordState.SENT -> row

        restored == null -> row.copy(receivedIn = receivedIn)

        // The server may not have it any more. An edit then has to bring every file again.
        else -> row.copy(receivedIn = receivedIn, item = "", review = "", status = "", reason = "")
    }

    /** The packages of this record that stay behind say where it is now. */
    private suspend fun noteHolder(record: String) = from.db.write { tx ->
        for (p in Tables.outbox.by(tx, "record", record)) {
            if (p.state == PackageState.WAITING) Tables.outbox.put(tx, p.copy(recordIn = to.person))
        }
    }

    /** Packages that moved before their record did have it with them now. */
    private suspend fun settleHere(record: String) = to.db.write { tx ->
        for (p in Tables.outbox.by(tx, "record", record).filter { it.recordIn == from.person }) {
            Tables.outbox.put(tx, p.copy(recordIn = ""))
            p.outcome?.let { settlePackage(tx, p.id, it, outboxOnly = false) }
        }
    }

    /** Sealed bytes of end-to-end encrypted records, which may have to be sent once more. */
    private suspend fun moveKept(record: String) {
        for (p in from.db.read { Tables.kept.by(it, "record", record) }) {
            // Broken off after it was sent once more, they are on their way there already.
            if (hasBytes(to, p.bytes)) continue
            to.writing.write {
                copySealed(from, to, p.bytes)
                to.db.write { Tables.kept.put(it, p) }
            }
        }
    }

    private suspend fun moveChanges() {
        val mine = from.changes.all().ifEmpty { return }
        // A change that was made here already began with what the later store shows. The two cannot be put on top of
        // each other, so there the server's row counts, as soon as it has both records.
        val moved = mine.map { it.row.record }.toSet()
        val taken = to.changes.all().filter { it.row.record !in moved }.map { it.place }.toSet()
        val receivedIn = nextPull()
        to.changes.take(
            mine.filter { it.place !in taken }.map { (row, change) ->
                val seen = row.copy(
                    seq = row.seq - BELOW,
                    item = if (restored != null) "" else row.item,
                    receivedIn = if (row.receivedIn == 0L) 0 else receivedIn
                )
                OwnChange(seen, change)
            }
        )
        from.db.write { Tables.changes.clear(it) }
    }

    private val OwnChange.place get() = change.run { Triple(project, list, row) }

    /** The number of the pull that will tell about everything that moves now. */
    private suspend fun nextPull(): Long = (to.db.read { Meta.pull.get(it) }?.number ?: 0) + 1

    /**
     * Asks for a complete state. Only that can tell of a record from the earlier store that the server does not have
     * it.
     */
    private suspend fun startPullAgain() = to.db.write { tx ->
        Meta.pull.get(tx)?.let { Meta.pull.put(tx, it.copy(cursor = "", open = false, resetting = false)) }
    }
}
