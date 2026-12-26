// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.crypto

import java.util.Base64
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class EncodingTest {
    @Test
    fun base64urlReadsWhatItWrites() {
        for (size in (0..70) + 60_000) {
            val bytes = randomBytes(size)
            val written = base64url(bytes)
            assertEquals(Base64.getUrlEncoder().withoutPadding().encodeToString(bytes), written)
            assertArrayEquals(bytes, fromBase64url(written))
        }
        assertEquals("-_-_", base64url(byteArrayOf(-5, -1, -65)))
    }

    @Test
    fun base64urlRefusesEveryOtherSpelling() {
        val wrong = listOf(
            "A", "AAAAA", "AA==", "AA=", "A A", "AA\n", "\nAA", "A+", "A/", "AB", "AAB", "é", "ক", "AAAAB\u0000", "=",
            "ＡＡ"
        )
        for (text in wrong) assertNull(text, fromBase64url(text))
    }

    @Test
    fun onlyOneSpellingOfEveryEndIsAccepted() {
        val letters = ('A'..'Z') + ('a'..'z') + ('0'..'9') + '-' + '_'
        assertEquals(4, letters.count { fromBase64url("A$it") != null })
        assertEquals(16, letters.count { fromBase64url("AA$it") != null })
        assertEquals(64, letters.count { fromBase64url("AAA$it") != null })
    }

    @Test
    fun hexIsLowerCaseWithLeadingZeros() {
        assertEquals("000f10a0ff", hex(byteArrayOf(0, 15, 16, -96, -1)))
    }

    @Test
    fun textMadeWholeLosesOnlyLonelyHalves() {
        assertEquals("a\ufffdb 😀 \ufffd\ufffd", wholeText("a\ud83db 😀 \ude00\ud83d"))
        assertEquals("অভিযাত্রা 😀", wholeText("অভিযাত্রা 😀"))
        assertTrue(isWholeText("😀"))
        assertFalse(isWholeText("\ud83d"))
        assertFalse(isWholeText("\ud83d\ud83d\ude00"))
        assertArrayEquals("\ufffd".toByteArray(), "\ud83d".utf8())
    }

    @Test
    fun bytesThatAreNotUtf8AreRefused() {
        assertEquals("\ufeffরহিমা", text("\ufeffরহিমা".toByteArray()))
        // Half of a pair, a zero written in two bytes, a number beyond Unicode, a character cut short.
        for (bytes in listOf("eda080", "c080", "f4908080", "e0a6", "ff")) {
            assertThrows(bytes, CharacterCodingException::class.java) { text(unhex(bytes)) }
        }
    }

    @Test
    fun randomNamesAreWellFormedAndNew() {
        val version4 = Regex("[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}")
        assertTrue(version4.matches(uuid()))
        assertEquals(16, fromBase64url(token())?.size)
        assertEquals(1000, List(1000) { token() }.toSet().size)
    }
}

fun unhex(text: String): ByteArray = text.chunked(2).map { it.toInt(16).toByte() }.toByteArray()
