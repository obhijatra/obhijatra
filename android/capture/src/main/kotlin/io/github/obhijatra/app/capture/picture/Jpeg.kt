// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.picture

import java.io.EOFException
import java.io.IOException
import java.io.InputStream
import java.io.SequenceInputStream

/**
 * What a JPEG file says before the picture itself begins. A photo file often tells where and when it was taken, on
 * which phone, and holds a small copy of the whole picture. [cleaned] cuts all that out of the file itself, so the
 * picture loses nothing.
 */
internal class Jpeg private constructor(private val segments: List<Segment>) {
    /** One block of the file, with its marker and its length. */
    private class Segment(val marker: Int, val bytes: ByteArray)

    private val exif = segments.find { it.marker == 0xe1 && it.bytes.hasText("Exif", 4) }?.bytes

    private val frame = segments.find { it.marker in 0xc0..0xcf && it.marker !in NOT_FRAMES && it.bytes.size >= 9 }

    /** In px as they stand in the file, before it is turned upright; 0 when the file does not say. */
    val longestSide: Int = frame?.let { maxOf(it.bytes.word(5), it.bytes.word(7)) } ?: 0

    /** Which way up the photo is, as Exif counts: 1 is upright, 2 to 8 are turned or mirrored. */
    val orientation: Int = exif?.let { block -> orientationAt(block)?.let { block.word(it.at, it.little) } } ?: 1

    /** The start of the same picture without what else the file says; the picture's own bytes follow it. */
    fun cleaned(orientation: Int = this.orientation): ByteArray {
        val upright = if (orientation in 2..8) onlyOrientation(orientation) else ByteArray(0)
        return segments.filter { it.isNeeded() }.fold(START + upright) { all, it -> all + it.bytes }
    }

    /** The Exif block for the same photo after it was drawn anew and upright. */
    fun exifForUpright(): ByteArray? = exif?.copyOf()?.also { block ->
        orientationAt(block)?.let { (at, little) ->
            block[at] = if (little) 1 else 0
            block[at + 1] = if (little) 0 else 1
        }
    }

    /** Colours need the profile (ICC) and Adobe's mark; the first block says that it is a JPEG at all. */
    private fun Segment.isNeeded(): Boolean = when (marker) {
        0xe0 -> bytes.hasText("JFIF", 4)
        0xe2 -> bytes.hasText("ICC_PROFILE", 4)
        0xee -> bytes.hasText("Adobe", 4)
        in 0xe0..0xef, COMMENT -> false
        else -> true
    }

    /** From the first scan to the end of the picture. Phones put films and further pictures behind it. */
    private class Scans(source: InputStream) : PieceStream(source) {
        private var afterMark = false
        private var lengthBytes = 2
        private var length = 0
        private var skip = 0
        private var ended = false

        override fun next(piece: ByteArray): Int {
            if (ended) return -1
            val count = source.read(piece)
            for (at in 0 until count) {
                see(piece.unsigned(at))
                if (ended) return at + 1
            }
            return count
        }

        private fun see(byte: Int) {
            when {
                skip > 0 -> skip--

                lengthBytes > 0 -> {
                    length = (length shl 8) or byte
                    if (--lengthBytes == 0) skip = maxOf(length - 2, 0)
                }

                !afterMark -> afterMark = byte == 0xff

                // Inside a scan FF is followed by 00 or a restart mark; other marks bring a block with a length.
                byte == 0xff -> Unit

                byte == 0 || byte in 0xd0..0xd7 -> afterMark = false

                byte == 0xd9 -> ended = true

                else -> {
                    afterMark = false
                    lengthBytes = 2
                    length = 0
                }
            }
        }
    }

    private data class Place(val at: Int, val little: Boolean)

    companion object {
        private val START = bytes(0xff, 0xd8)
        private val FIRST_SCAN = bytes(0xff, 0xda)
        private const val COMMENT = 0xfe
        private val NOT_FRAMES = setOf(0xc4, 0xc8, 0xcc)

        /** Far more than any camera writes; a file with more is not worth a cheap phone's memory. */
        private const val MOST = 8 * 1024 * 1024

        /** Reads up to the picture's own bytes. Null for a file that is no JPEG, breaks off or makes no sense. */
        fun read(source: InputStream): Jpeg? = try {
            if (source.take(2).contentEquals(START)) segments(source)?.let(::Jpeg) else null
        } catch (_: EOFException) {
            null
        }

        private fun segments(source: InputStream): List<Segment>? {
            val segments = mutableListOf<Segment>()
            var all = 0
            while (all < MOST) {
                if (source.read() != 0xff) return null
                var marker = source.read()
                while (marker == 0xff) marker = source.read()
                if (marker == 0xda) return segments
                val length = source.take(2)
                if (marker < 0 || length.word(0) < 2) return null
                val rest = source.take(length.word(0) - 2)
                segments += Segment(marker, bytes(0xff, marker) + length + rest)
                all += rest.size
            }
            return null
        }

        /** The picture that [open] gives, without anything else that the file says. */
        fun cleaned(orientation: Int? = null, open: () -> InputStream): InputStream {
            val source = open()
            try {
                val jpeg = read(source) ?: throw IOException("the picture has changed since it was looked at")
                val start = jpeg.cleaned(orientation ?: jpeg.orientation) + FIRST_SCAN
                return SequenceInputStream(start.inputStream(), Scans(source))
            } catch (e: IOException) {
                source.close()
                throw e
            }
        }

        fun withExif(jpeg: ByteArray, exif: ByteArray): ByteArray = START + exif + jpeg.copyOfRange(2, jpeg.size)

        /** Where the number that says which way up the photo is stands in its Exif block. */
        private fun orientationAt(exif: ByteArray): Place? {
            val start = 10
            if (exif.size < start + 14) return null
            val little = exif.hasText("II", start)
            val offset = exif.number(start + 4, little)
            if (offset < 0 || offset > exif.size - start - 2) return null
            val first = start + offset
            return (0 until exif.word(first, little)).asSequence()
                .map { first + 2 + 12 * it }
                .takeWhile { it + 12 <= exif.size }
                .find { exif.word(it, little) == 0x0112 }
                ?.let { Place(it + 8, little) }
        }

        /** An Exif block that says which way up the photo is and nothing else. */
        private fun onlyOrientation(value: Int) = bytes(
            0xff, 0xe1, 0, 34, 0x45, 0x78, 0x69, 0x66, 0, 0,
            0x4d, 0x4d, 0, 42, 0, 0, 0, 8,
            0, 1, 0x01, 0x12, 0, 3, 0, 0, 0, 1, 0, value, 0, 0,
            0, 0, 0, 0
        )

        private fun bytes(vararg values: Int) = ByteArray(values.size) { values[it].toByte() }
    }
}
