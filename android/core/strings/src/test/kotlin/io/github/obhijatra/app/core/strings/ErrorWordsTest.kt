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

    /** Every code that the device layer knows; one that is added there needs words here. */
    private val deviceCodes = listOf(
        "locked", "wrong_pin", "pin_wait", "pin_locked", "pin_too_short", "pin_too_simple", "offline_too_long",
        "storage_full", "storage_unavailable", "keys_unavailable", "app_too_old", "damaged", "not_found",
        "open_elsewhere", "no_connection", "server_error", "busy", "refused", "bad_link", "bad_code",
        "code_invalid", "too_many_attempts", "not_supported", "wrong_site", "not_compared", "key_in_use",
        "cannot_open", "bad_signature", "unknown_device", "device_revoked", "account_disabled", "nonce_expired",
        "bad_page", "bad_receipt", "file_damaged", "form_not_ready", "form_closed", "keys_not_accepted",
        "update_needed", "edit_not_allowed", "record_too_large", "file_too_large", "too_many_files",
        "bad_file_name", "file_missing", "not_a_draft", "unsent_records", "unexpected"
    )

    @Test
    fun `every code of the device layer has words of its own`() {
        for (context in listOf(english, bangla)) {
            val general = context.words(R.string.errors_unknown)
            for (code in deviceCodes) assertNotEquals(code, general, context.errorWords(code))
        }
    }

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
}
