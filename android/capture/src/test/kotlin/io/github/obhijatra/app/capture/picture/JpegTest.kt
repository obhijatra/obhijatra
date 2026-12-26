// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.picture

import java.io.InputStream
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Test

/** The parts of a JPEG, put together by hand; no Android needed. */
class JpegTest {
    private fun bytes(vararg values: Int) = ByteArray(values.size) { values[it].toByte() }

    private fun block(marker: Int, content: ByteArray): ByteArray {
        val length = content.size + 2
        return bytes(0xff, marker, length shr 8, length and 0xff) + content
    }

    private val start = bytes(0xff, 0xd8)
    private val jfif = block(0xe0, "JFIF".toByteArray() + ByteArray(10))
    private val frame = block(0xc0, bytes(8, 0x02, 0x58, 0x03, 0x20, 3))
    private val scan = block(0xda, bytes(1, 2, 3)) + bytes(5, 0xff, 0, 6, 0xff, 0xd3, 7)
    private val end = bytes(0xff, 0xd9)

    private fun cleaned(jpeg: ByteArray) = Jpeg.cleaned { jpeg.inputStream() }.use(InputStream::readBytes)

    @Test
    fun onlyBlocksThatThePictureNeedsAreKept() {
        val profile = block(0xe2, "ICC_PROFILE".toByteArray() + bytes(0, 1, 1, 9))
        val adobe = block(0xee, "Adobe".toByteArray() + ByteArray(7))
        val tables = block(0xdb, ByteArray(65))
        val telling = block(0xe1, "http://ns.adobe.com/xap/1.0/".toByteArray()) +
            block(0xe2, "MPF".toByteArray() + ByteArray(20)) +
            block(0xed, "Photoshop 3.0".toByteArray()) +
            block(0xfe, "a comment".toByteArray())

        val photo = start + jfif + telling + profile + adobe + tables + frame + scan + end

        assertArrayEquals(start + jfif + profile + adobe + tables + frame + scan + end, cleaned(photo))
        assertEquals(800, Jpeg.read(photo.inputStream())?.longestSide)
    }

    @Test
    fun aPictureInSeveralScansIsKeptWhole() {
        // The end mark inside a table between two scans is not the end.
        val between = block(0xc4, bytes(1, 0xff, 0xd9, 2)) + bytes(0xff)
        val photo = start + frame + scan + between + scan + end
        assertArrayEquals(photo, cleaned(photo + "behind".toByteArray()))
    }

    @Test
    fun everyByteCanStandAtTheEdgeOfAPiece() {
        val long = block(0xda, bytes(1)) + ByteArray(200_000) { if (it % 2 == 0) 0xff.toByte() else 0 }
        val photo = start + frame + long + end
        val slow = {
            object : InputStream() {
                val source = (photo + ByteArray(5)).inputStream()

                override fun read() = source.read()

                override fun read(to: ByteArray, offset: Int, length: Int) = source.read(to, offset, minOf(length, 7))
            }
        }
        assertArrayEquals(photo, Jpeg.cleaned(open = slow).use(InputStream::readBytes))
        val single =
            Jpeg.cleaned(open = slow).use { stream -> generateSequence { stream.read().takeIf { it >= 0 } }.count() }
        assertEquals(photo.size, single)
    }

    @Test
    fun whatIsNoJpegIsNotTakenForOne() {
        assertNotNull(Jpeg.read((start + frame + scan).inputStream()))
        listOf(
            ByteArray(0),
            start,
            start + frame,
            start + bytes(0xff, 0xe1, 0, 1),
            start + bytes(1, 2, 3, 4, 5, 6),
            bytes(0x89, 0x50, 0x4e, 0x47, 1, 2, 3, 4)
        ).forEach { assertNull(Jpeg.read(it.inputStream())) }
    }

    @Test
    fun aDamagedExifBlockDoesNoHarm() {
        val exif = "Exif".toByteArray() + bytes(0, 0)
        val header = "MM".toByteArray() + bytes(0, 42)
        listOf(
            exif,
            exif + header + bytes(0x7f, 0xff, 0xff, 0xff) + ByteArray(8),
            exif + header + bytes(0xff, 0xff, 0xff, 0xff) + ByteArray(8),
            exif + header + bytes(0, 0, 0, 8, 0xff, 0xff) + ByteArray(6)
        ).forEach { block ->
            val photo = start + block(0xe1, block) + frame + scan + end
            assertArrayEquals(start + frame + scan + end, cleaned(photo))
        }
    }

    @Test
    fun theWayUpIsReadInBothOrdersOfBytes() {
        val little = "II".toByteArray() + bytes(42, 0, 8, 0, 0, 0, 1, 0, 0x12, 1, 3, 0, 1, 0, 0, 0, 8, 0, 0, 0)
        val big = "MM".toByteArray() + bytes(0, 42, 0, 0, 0, 8, 0, 1, 1, 0x12, 0, 3, 0, 0, 0, 1, 0, 8, 0, 0)
        listOf(little, big).forEach { tiff ->
            val photo = start + block(0xe1, "Exif".toByteArray() + bytes(0, 0) + tiff) + frame + scan + end
            assertEquals(8, Jpeg.read(photo.inputStream())?.orientation)
            assertEquals(8, Jpeg.read(cleaned(photo).inputStream())?.orientation)
        }
    }
}
