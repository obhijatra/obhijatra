// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code.DAMAGED
import io.github.obhijatra.app.sync.device.DeviceError.Code.NOT_A_DRAFT
import io.github.obhijatra.app.sync.device.phone.Writer
import java.io.OutputStream
import kotlin.coroutines.CoroutineContext
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withContext

/** A record that has been sealed and signed, ready to take its place in the outbox. */
internal class Packed(
    val row: PackageRow,
    /** The chain that the manifest was linked to. */
    val before: ChainState,
    /** States in which the record may be when it becomes a package. */
    val from: Set<RecordState>,
    /** The record's new head, encrypted. */
    val head: ByteArray,
    /** The answers that were sealed, encrypted; null when they are those that are stored. */
    val body: BodyRow?,
    val changes: List<ChangeRow>,
    /** The files that the record names. Others are photos that were taken and then left out of the answers. */
    val files: Set<String>,
    val keepDays: Int,
    /** For a correction: what the revisions before it have changed. */
    val earlier: List<ChangeRow> = emptyList()
)

/** Sealed records on their way to the server. Everything here works while the store is locked. */
internal class Outbox(private val c: VaultContext) {
    suspend fun chain(): ChainState = c.db.read { Meta.chain.get(it) } ?: ChainState()

    /** Takes in the sealed bytes of one part of a package. Closing it stores the end. Writing blocks. */
    suspend fun sealedTo(name: String, part: Int): OutputStream = SealedOutput(currentCoroutineContext()) { n, piece ->
        c.db.write { Tables.sealed.put(it, name, part, n, box = piece) }
    }

    /** Reads sealed bytes of one part from any position. */
    suspend fun read(p: PackageRow, part: Int, from: Long, length: Int): ByteArray {
        val bytes = ByteArray(length)
        var have = 0
        while (have < length) {
            val at = from + have
            val piece = c.db.read { Tables.sealed.get(it, p.bytes, part, at / PIECE) } ?: throw DeviceError(DAMAGED)
            val start = (at % PIECE).toInt()
            val n = minOf(length - have, piece.size - start)
            if (n <= 0) throw DeviceError(DAMAGED)
            piece.copyInto(bytes, have, start, start + n)
            have += n
        }
        return bytes
    }

    /** Deletes the sealed bytes of a package that did not come about. */
    suspend fun discard(name: String) = withContext(NonCancellable) {
        // If its transaction did go through, the bytes belong to it.
        c.db.write { tx -> if (!Tables.outbox.has(tx, name)) Tables.sealed.delete(tx, name) }
    }

    /**
     * The one transaction in which a record becomes a package, so that there is no moment at which it is neither.
     * Needs the lock "chain".
     */
    suspend fun commit(packed: Packed) = c.db.write { tx ->
        val row = packed.row
        val record = Tables.records.get(tx, row.record)
        if (record == null || record.state !in packed.from) throw DeviceError(NOT_A_DRAFT)
        advanceChain(tx, packed.before, row)
        for (table in listOf(Tables.outbox, Tables.kept)) {
            for (old in table.by(tx, "record", record.id)) {
                table.delete(tx, old.id)
                Tables.sealed.delete(tx, old.bytes)
            }
        }
        Files.deleteOf(tx, record.id, but = packed.files)
        // Those that it made when it was finished first go on counting, but not its old receipt.
        noteChanges(tx, record.id) { it.copy(receivedIn = 0, refused = false) }
        for ((id, n) in packed.earlier) {
            val change = Tables.changes.get(tx, id, n)?.takeIf { row.instance != it.instance } ?: continue
            Tables.changes.put(tx, change.copy(later = (change.later + row.instance).distinct()))
        }
        packed.changes.forEach { Tables.changes.put(tx, it) }
        Tables.outbox.put(tx, row)
        packed.body?.let { Tables.bodies.put(tx, it) }
        Tables.records.put(
            tx,
            record.copy(
                instance = row.instance,
                state = RecordState.FINAL,
                finalAt = if (record.finalAt > 0) record.finalAt else row.createdAt,
                updatedAt = row.createdAt,
                sentAt = 0,
                sentBy = "",
                purgeAt = 0,
                keepDays = packed.keepDays,
                status = "",
                reason = "",
                mode = row.mode,
                receivedIn = 0,
                gone = false,
                box = packed.head
            )
        )
    }

    companion object {
        /** Makes sure that nothing else was linked meanwhile, and moves the end of the chain. */
        fun advanceChain(tx: Writer, before: ChainState, row: PackageRow) {
            val now = Meta.chain.get(tx) ?: ChainState()
            check(now.seq == before.seq) { "two packages were linked at the same time" }
            Meta.chain.put(tx, ChainState(row.seq, row.hash))
        }
    }
}

/** Gathers what the sealer writes into pieces of 1 MiB. Ends with the coroutine that asked for it. */
private class SealedOutput(
    private val asked: CoroutineContext,
    private val store: suspend (n: Int, piece: ByteArray) -> Unit
) : OutputStream() {
    private val piece = ByteArray(PIECE)
    private var have = 0
    private var n = 0

    override fun write(byte: Int) = write(byteArrayOf(byte.toByte()), 0, 1)

    override fun write(bytes: ByteArray, offset: Int, length: Int) {
        var at = offset
        while (at < offset + length) {
            val part = minOf(offset + length - at, PIECE - have)
            bytes.copyInto(piece, have, at, at + part)
            have += part
            at += part
            if (have == PIECE) store()
        }
    }

    override fun close() {
        if (have > 0) store()
    }

    private fun store() {
        asked.ensureActive()
        runBlocking { store(n++, if (have == PIECE) piece else piece.copyOf(have)) }
        have = 0
    }
}
