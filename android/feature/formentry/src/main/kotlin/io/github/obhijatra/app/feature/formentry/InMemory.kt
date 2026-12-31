// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import io.github.obhijatra.app.capture.TooLargeHere
import io.github.obhijatra.app.capture.ifItFits
import java.io.IOException
import java.io.InputStream

/**
 * A file of a form or a record in memory, as its files are encrypted and have no path that Android could read. It is in
 * pieces, so that it is never there twice while it is read, and a full memory needs no long free stretch for it.
 */
internal class InMemory private constructor(private val pieces: List<ByteArray>, val size: Int) {
    /** Copies up to [count] bytes from [position] on, and gives how many; -1 at the end. */
    fun read(position: Long, to: ByteArray, offset: Int, count: Int): Int {
        if (position >= size) return -1
        val from = position.toInt()
        val most = minOf(count, size - from)
        var done = 0
        while (done < most) {
            val at = (from + done) % PIECE
            val part = minOf(most - done, PIECE - at)
            pieces[(from + done) / PIECE].copyInto(to, offset + done, at, at + part)
            done += part
        }
        return most
    }

    /** All of it in one stretch. */
    fun whole(): ByteArray = ByteArray(size).also { read(0, it, 0, size) }

    companion object {
        /** An hour of speech and any photo are smaller; more would leave a cheap phone no memory for the rest. */
        const val MOST = 30 * 1024 * 1024

        private const val PIECE = 64 * 1024

        /** @throws TooLargeHere when it is larger than [MOST], or when there is no room for it now. */
        @Throws(IOException::class)
        fun of(stream: InputStream): InMemory = ifItFits {
            val pieces = mutableListOf<ByteArray>()
            var size = 0
            do {
                val piece = ByteArray(PIECE)
                val count = stream.fill(piece)
                size += count
                if (size > MOST) throw TooLargeHere()
                pieces += piece
            } while (count == PIECE)
            InMemory(pieces, size)
        }

        /** Less than the whole [piece] only at the end. InputStream.readNBytes is missing on Android 10. */
        private fun InputStream.fill(piece: ByteArray): Int {
            var done = 0
            while (done < piece.size) {
                val count = read(piece, done, piece.size - done)
                if (count < 0) break
                done += count
            }
            return done
        }
    }
}
