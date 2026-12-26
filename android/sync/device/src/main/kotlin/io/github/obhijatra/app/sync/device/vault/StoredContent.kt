// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code.DAMAGED
import java.io.InputStream

/** The number of the last piece of a file; an empty file has one piece, too. */
internal fun lastPiece(size: Long): Int = (maxOf(0, size - 1) / PIECE).toInt()

/**
 * The bytes of a stored file, from any position on: for a player, an image decoder, the form engine or the
 * server. One decrypted piece of 1 MiB is in memory at a time. Reading blocks, so it never happens on the main
 * thread; it throws DeviceError, which is an IOException: LOCKED as soon as the store is locked, and DAMAGED.
 */
class StoredContent internal constructor(
    val size: Long,
    private val checkOpen: () -> Unit,
    private val read: (n: Int, last: Boolean) -> ByteArray
) {
    private var recent: Pair<Int, ByteArray>? = null

    /** Reads up to [length] bytes and returns how many, or -1 at the end of the file. */
    @Synchronized
    fun readAt(position: Long, into: ByteArray, offset: Int = 0, length: Int = into.size - offset): Int {
        try {
            checkOpen()
        } catch (e: DeviceError) {
            recent = null
            throw e
        }
        // Also for an empty file: that its one piece is there and whole says that nothing was cut off.
        val piece = piece((position.coerceAtMost(maxOf(0, size - 1)) / PIECE).toInt())
        if (length == 0) return 0
        if (position >= size) return -1
        val start = (position % PIECE).toInt()
        val n = minOf(length, piece.size - start)
        piece.copyInto(into, offset, start, start + n)
        return n
    }

    fun stream(): InputStream = object : InputStream() {
        private var at = 0L

        override fun read(): Int = ByteArray(1).let { if (read(it, 0, 1) < 0) -1 else it[0].toInt() and 0xff }

        override fun read(into: ByteArray, offset: Int, length: Int): Int =
            readAt(at, into, offset, length).also { if (it > 0) at += it }

        override fun skip(n: Long): Long = n.coerceIn(0, size - at).also { at += it }

        override fun available(): Int = minOf(size - at, PIECE - at % PIECE).toInt()
    }

    private fun piece(n: Int): ByteArray {
        recent?.let { (number, piece) -> if (number == n) return piece }
        val last = n == lastPiece(size)
        val piece = read(n, last)
        if (piece.size.toLong() != if (last) size - n * PIECE.toLong() else PIECE.toLong()) throw DeviceError(DAMAGED)
        recent = n to piece
        return piece
    }
}
