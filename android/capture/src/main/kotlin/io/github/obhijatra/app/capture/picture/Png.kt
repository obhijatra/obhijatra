// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.picture

import java.io.EOFException
import java.io.IOException
import java.io.InputStream

/** A PNG without the blocks that say more than the picture shows. */
internal class Png(source: InputStream) : PieceStream(source) {
    private var started = false
    private var left = 0L
    private var ended = false

    override fun next(piece: ByteArray): Int = when {
        !started -> {
            started = true
            source.take(SIGNATURE.size).copyInto(piece)
            SIGNATURE.size
        }

        left > 0 -> {
            val count = source.read(piece, 0, minOf(left, piece.size.toLong()).toInt())
            if (count < 0) throw EOFException()
            left -= count
            count
        }

        ended -> -1

        else -> block(piece)
    }

    private fun block(piece: ByteArray): Int {
        val head = source.take(8)
        val length = head.number(0)
        if (length < 0) throw IOException("a broken PNG")
        // The four bytes behind a block are its checksum.
        left = length + 4L
        if (TELLING.any { head.hasText(it, 4) }) {
            while (left > 0) next(piece)
            return 0
        }
        ended = head.hasText("IEND", 4)
        head.copyInto(piece)
        return head.size
    }

    companion object {
        private val SIGNATURE = byteArrayOf(0x89.toByte(), 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a)
        private val TELLING = listOf("eXIf", "tEXt", "zTXt", "iTXt", "tIME")

        /** In px; null for a file that is no PNG. */
        fun longestSide(source: InputStream): Int? = try {
            val start = source.take(SIGNATURE.size + 16)
            val isPng = start.copyOf(SIGNATURE.size).contentEquals(SIGNATURE) && start.hasText("IHDR", 12)
            if (isPng) maxOf(start.number(16), start.number(20)).takeIf { it > 0 } else null
        } catch (_: EOFException) {
            null
        }
    }
}
