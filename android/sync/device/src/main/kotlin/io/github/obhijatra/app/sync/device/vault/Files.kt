// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.core.crypto.digestOf
import io.github.obhijatra.app.core.crypto.hex
import io.github.obhijatra.app.core.crypto.hmacSha256
import io.github.obhijatra.app.core.crypto.isFileName
import io.github.obhijatra.app.core.crypto.plainType
import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.core.crypto.uuid
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code.BAD_FILE_NAME
import io.github.obhijatra.app.sync.device.DeviceError.Code.DAMAGED
import io.github.obhijatra.app.sync.device.DeviceError.Code.FILE_DAMAGED
import io.github.obhijatra.app.sync.device.DeviceError.Code.FILE_TOO_LARGE
import io.github.obhijatra.app.sync.device.DeviceError.Code.NOT_A_DRAFT
import io.github.obhijatra.app.sync.device.DeviceError.Code.NOT_FOUND
import io.github.obhijatra.app.sync.device.DeviceError.Code.TOO_MANY_FILES
import io.github.obhijatra.app.sync.device.phone.Writer
import io.github.obhijatra.app.sync.device.sync.Policy
import java.io.InputStream
import java.text.Collator
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withContext
import kotlinx.serialization.Serializable

/** Files are encrypted in pieces of this size (contracts/crypto-v1.md, section 4). */
internal const val PIECE = 1 shl 20

const val MOST_FILES = 500

/** The owner of form definitions and their attachments. */
internal const val LIBRARY = "library"

data class StoredFile(
    val id: String,
    /** The record that it belongs to. */
    val owner: String,
    val name: String,
    val type: String,
    val size: Long,
    /** Bytes that are here; fewer than [size] while it is being downloaded. */
    val have: Long,
    val complete: Boolean,
    /** The instance of the earlier revision that this file was copied from, or "". */
    val from: String
)

@Serializable
internal data class Label(val name: String, val type: String)

/** Encrypted files of any size, written and read piece by piece. */
class Files internal constructor(private val c: VaultContext, private val policy: suspend () -> Policy) {
    /** The files of one record, by name. */
    suspend fun list(record: String): List<StoredFile> = c.off {
        val rows = c.db.read { Tables.files.by(it, "owner", record) }
        rows.filter { it.complete }.map(::describe).sortedWith(compareBy(Collator.getInstance()) { it.name })
    }

    suspend fun get(id: String): StoredFile? = row(id)?.let { c.off { describe(it) } }

    /**
     * Stores a photo, recording or other file for a draft, and does not close [content]. A file of the same name
     * (whatever its case) is replaced once the new one is safe. [size], if it is known before, only serves to
     * refuse early what will not fit.
     */
    suspend fun add(record: String, name: String, type: String, content: InputStream, size: Long? = null): StoredFile =
        c.off {
            if (!isFileName(name)) throw DeviceError(BAD_FILE_NAME)
            val most = policy().maxFileBytes
            if (size != null && size > most) throw DeviceError(FILE_TOO_LARGE)
            val others = list(record)
            val replaced = others.filter { it.name.lowercase() == name.lowercase() }
            if (others.size - replaced.size >= MOST_FILES) throw DeviceError(TOO_MANY_FILES)
            val new = NewFile(uuid(), record, Label(name, plainType(type)), size = size)
            val stored = c.writing.write {
                store(new, content, most) { tx ->
                    if (Tables.records.get(tx, record)?.state != RecordState.DRAFT) throw DeviceError(NOT_A_DRAFT)
                    replaced.forEach { delete(tx, it.id) }
                }
            }
            c.changed(Topic.RECORDS)
            describe(stored)
        }

    suspend fun remove(ids: Collection<String>) = c.db.write { tx -> ids.forEach { delete(tx, it) } }

    /** The content of a file. Throws DAMAGED if a piece is missing, moved or changed. */
    suspend fun content(id: String): StoredContent = content(row(id) ?: throw DeviceError(NOT_FOUND))

    internal fun content(row: FileRow) =
        StoredContent(row.size, { c.opened() }) { n, last -> runBlocking { piece(row.id, n, last) } }

    /**
     * Copies every file of one record to another that is about to be made, and notes from which instance it comes.
     * Needs the write lock.
     */
    internal suspend fun copyAll(from: String, instance: String, to: String) {
        for (file in list(from)) take(this, file.copy(from = instance), uuid(), to)
    }

    /** Copies a file of this store or another. Needs the write lock. */
    internal suspend fun take(from: Files, file: StoredFile, id: String, owner: String) {
        val new = NewFile(id, owner, Label(file.name, file.type), file.from, file.size)
        c.off { from.content(file.id).stream().use { store(new, it, Long.MAX_VALUE) } }
    }

    private class NewFile(
        val id: String,
        val owner: String,
        val label: Label,
        val from: String = "",
        val size: Long? = null
    )

    /** [finish] runs in the same transaction that makes the file count. */
    private suspend fun store(file: NewFile, content: InputStream, most: Long, finish: (Writer) -> Unit = {}): FileRow {
        file.size?.let(c::ensureRoom)
        val row = begin(file.id, file.owner, file.label, file.size ?: 0, file.from)
        try {
            var have = 0L
            var n = 0
            var piece = content.upTo(PIECE)
            while (true) {
                // Which piece is the last is encrypted with it, so the next one has to be read first.
                val next = if (piece.size < PIECE) null else content.upTo(PIECE).takeIf { it.isNotEmpty() }
                have += piece.size
                if (have > most) throw DeviceError(FILE_TOO_LARGE)
                if (file.size == null) c.ensureRoom(piece.size.toLong())
                val box = c.lock(CHUNKS, "${file.id}|$n", piece, column(last = next == null))
                c.db.write { Tables.chunks.put(it, file.id, n, box = box) }
                piece = next ?: break
                n++
            }
            val done = row.copy(have = have, size = have, complete = true)
            c.db.write { tx ->
                finish(tx)
                Tables.files.put(tx, done)
            }
            return done
        } catch (e: Throwable) {
            removeUnfinished(file.id, e)
            throw e
        }
    }

    /** If this fails too, the file is swept up as litter some time. */
    private suspend fun removeUnfinished(id: String, reason: Throwable) = withContext(NonCancellable) {
        try {
            // Somebody who stopped waiting at the last moment may not know that the file is complete.
            c.db.write { tx -> if (Tables.files.get(tx, id)?.complete == false) delete(tx, id) }
        } catch (e: Exception) {
            reason.addSuppressed(e)
        }
    }

    // ---- Files that arrive in parts, from the server ----

    /**
     * The ID under which a file with this hash is kept, the same for every form that uses it. It is keyed, so
     * that nobody can look for a known file without opening the store.
     */
    internal fun idFor(sha256: String): String {
        val opened = c.opened()
        return opened.fileIds[sha256]
            ?: c.with(opened.index) { hex(hmacSha256(it, sha256.utf8())) }.also { opened.fileIds[sha256] = it }
    }

    /** Makes an empty file that [append] fills. */
    internal suspend fun begin(id: String, owner: String, label: Label, size: Long, from: String = ""): FileRow {
        val box = c.off { c.lockJson(FILES, id, Label.serializer(), label) }
        val row = FileRow(id, owner, size = size, from = from, box = box)
        c.db.write { tx ->
            delete(tx, id)
            Tables.files.put(tx, row)
        }
        return row
    }

    /** Adds the next bytes of a file and returns how many there are now. */
    internal suspend fun append(id: String, bytes: ByteArray): Long = c.off {
        val row = row(id) ?: throw DeviceError(NOT_FOUND)
        val have = row.have + bytes.size
        if (have > row.size) throw DeviceError(FILE_DAMAGED)
        val first = (row.have / PIECE).toInt()
        // The newest piece may be partly filled; it is written again with what is added to it.
        val waiting = if (row.have % PIECE > 0) piece(id, first, last = false) + bytes else bytes
        val last = lastPiece(row.size)
        val boxes = (0..maxOf(0, waiting.size - 1) / PIECE).map { i ->
            val plain = waiting.copyOfRange(i * PIECE, minOf(waiting.size, (i + 1) * PIECE))
            c.lock(CHUNKS, "$id|${first + i}", plain, column(first + i == last && have == row.size))
        }
        c.db.write { tx ->
            if (Tables.files.get(tx, id)?.have != row.have) throw DeviceError(NOT_FOUND)
            boxes.forEachIndexed { i, box -> Tables.chunks.put(tx, id, first + i, box = box) }
            Tables.files.put(tx, row.copy(have = have))
        }
        have
    }

    /** Checks a file that has arrived in full. A file with the wrong hash is thrown away. */
    internal suspend fun accept(id: String, sha256: String): Boolean = c.off {
        val row = row(id) ?: throw DeviceError(NOT_FOUND)
        val good = content(row).stream().use(::digestOf).sha256 == sha256
        c.db.write { tx ->
            // Nobody may have deleted it while it was being read.
            if (good && Tables.files.get(tx, id)?.have != row.size) throw DeviceError(NOT_FOUND)
            if (good) Tables.files.put(tx, row.copy(complete = true)) else delete(tx, id)
        }
        good
    }

    internal suspend fun row(id: String): FileRow? = c.db.read { Tables.files.get(it, id) }

    private fun describe(row: FileRow): StoredFile {
        val label = c.openJson(FILES, row.id, Label.serializer(), row.box)
        return StoredFile(row.id, row.owner, label.name, label.type, row.size, row.have, row.complete, row.from)
    }

    private suspend fun piece(id: String, n: Int, last: Boolean): ByteArray {
        val box = c.db.read { Tables.chunks.get(it, id, n) } ?: throw DeviceError(DAMAGED)
        return c.open(CHUNKS, "$id|$n", box, column(last))
    }

    private fun column(last: Boolean) = if (last) "last" else "more"

    internal companion object {
        private const val FILES = "files"
        private const val CHUNKS = "chunks"

        fun delete(tx: Writer, id: String) {
            Tables.files.delete(tx, id)
            Tables.chunks.delete(tx, id)
        }

        /** Every file of one owner. */
        fun deleteOf(tx: Writer, owner: String, but: Set<String> = emptySet()) =
            Tables.files.by(tx, "owner", owner).filter { it.id !in but }.forEach { delete(tx, it.id) }
    }
}

/** The next bytes of a stream: as many as asked for, unless it ends before. */
internal fun InputStream.upTo(size: Int): ByteArray {
    val piece = ByteArray(size)
    var have = 0
    while (have < size) {
        val n = read(piece, have, size - have)
        if (n < 0) return piece.copyOf(have)
        have += n
    }
    return piece
}
