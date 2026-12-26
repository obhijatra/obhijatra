// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.picture

import java.io.EOFException
import java.io.InputStream

/** A stream that is made piece by piece from another one, so that a large file never has to be in memory. */
internal abstract class PieceStream(protected val source: InputStream) : InputStream() {
    private val piece = ByteArray(64 * 1024)
    private var at = 0
    private var end = 0

    /** Puts the next bytes at the start of [piece] and returns how many there are, 0 for none yet, -1 at the end. */
    protected abstract fun next(piece: ByteArray): Int

    private fun fill(): Boolean {
        while (at == end) {
            at = 0
            end = 0
            val count = next(piece)
            if (count < 0) return false
            end = count
        }
        return true
    }

    override fun read(): Int = if (fill()) piece[at++].toInt() and 0xff else -1

    override fun read(to: ByteArray, offset: Int, length: Int): Int {
        if (length == 0) return 0
        if (!fill()) return -1
        val count = minOf(length, end - at)
        piece.copyInto(to, offset, at, at + count)
        at += count
        return count
    }

    override fun close() = source.close()
}

/** Reads exactly [count] bytes. InputStream.readNBytes is missing on Android 10. */
internal fun InputStream.take(count: Int): ByteArray {
    val bytes = ByteArray(count)
    var at = 0
    while (at < count) {
        val read = read(bytes, at, count - at)
        if (read < 0) throw EOFException()
        at += read
    }
    return bytes
}

internal fun ByteArray.unsigned(at: Int): Int = this[at].toInt() and 0xff

internal fun ByteArray.word(at: Int, little: Boolean = false): Int =
    if (little) unsigned(at) or (unsigned(at + 1) shl 8) else (unsigned(at) shl 8) or unsigned(at + 1)

internal fun ByteArray.number(at: Int, little: Boolean = false): Int = if (little) {
    word(at, true) or (word(at + 2, true) shl 16)
} else {
    (word(at) shl 16) or word(at + 2)
}

internal fun ByteArray.hasText(text: String, at: Int): Boolean =
    size >= at + text.length && text.indices.all { unsigned(at + it) == text[it].code }
