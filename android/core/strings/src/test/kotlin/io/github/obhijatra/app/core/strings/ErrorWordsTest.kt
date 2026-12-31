// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.strings

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36])
class ErrorWordsTest {
    private val english = contextIn("en-GB")
    private val bangla = contextIn("bn-BD-u-nu-beng")

    @Test
    fun `a code of the server that the device layer does not know`() {
        assertEquals(english.words(R.string.errors_too_fast), english.errorWords("too_fast"))
    }

    @Test
    fun `a code that nobody knows is not shown to anybody`() {
        for (code in listOf("brand_new", "", "Not a code at all: 7/7", "../device_locked")) {
            assertEquals(english.words(R.string.errors_unknown), english.errorWords(code))
        }
    }

    @Test
    fun `nothing is promised where the app does not try again by itself`() {
        for (code in listOf("no_connection", "server_error", "busy")) {
            assertNotEquals(english.errorWords(code), english.errorWords(code, triesAgain = false))
            assertFalse("by itself" in english.errorWords(code, triesAgain = false))
        }
        assertEquals(english.errorWords("wrong_site"), english.errorWords("wrong_site", triesAgain = false))
    }

    @Test
    fun `a reason is an error while the record waits, and the office's afterwards`() {
        assertEquals("", english.reasonWords("", waiting = true))
        assertEquals(english.words(R.string.device_storage_full), english.reasonWords("storage_full", waiting = true))
        assertEquals(
            english.words(R.string.device_reason_unknown),
            english.reasonWords("storage_full", waiting = false)
        )
        // This one is both: "a photo is missing here" and "the server lacks a photo".
        assertEquals(english.words(R.string.device_file_missing), english.reasonWords("file_missing", waiting = true))
        assertEquals(
            english.words(R.string.device_reason_file_missing),
            english.reasonWords("file_missing", waiting = false)
        )
        assertEquals(
            english.words(R.string.device_reason_unknown_form),
            english.reasonWords("unknown_form", waiting = true)
        )
        // Set aside, because the copy on its way was damaged: a button helps then, not patience.
        assertTrue("Send again" in english.reasonWords("damaged", waiting = false))
        assertTrue("অফিস" in bangla.reasonWords("conflict", waiting = false))
    }

    @Test
    fun `what the server only puts off does not need the person`() {
        fun assertSaid(words: Int, reason: String) =
            assertEquals(reason, english.words(words), english.reasonWords(reason, waiting = true))
        for (reason in listOf("too_fast", "too_slow", "busy")) assertSaid(R.string.device_busy, reason)
        // The server has forgotten the package. The record is on this device all the same.
        for (reason in listOf("not_found", "internal", "brand_new")) assertSaid(R.string.device_server_error, reason)
        assertSaid(R.string.device_reason_too_many_open, "too_many_open")
    }
}
