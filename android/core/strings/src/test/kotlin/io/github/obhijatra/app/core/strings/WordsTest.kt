// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.strings

import android.icu.text.MessageFormat
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36])
class WordsTest {
    private val english = contextIn("en-GB")
    private val bangla = contextIn("bn-BD-u-nu-beng")

    @Test
    fun `values are filled in, numbers in the language's own way`() {
        assertEquals(
            "1,234 of 1,234,567 shown",
            english.words(R.string.common_shown_of, "n" to 1234, "total" to 1234567)
        )
        assertEquals("“a'b {c}” ফাইলটি বেশি বড়। সর্বোচ্চ ৮৪ kB দেওয়া যায়।", tooBig(bangla))
        assertEquals("“a'b {c}” is too large. The limit is 84 kB.", tooBig(english))
    }

    @Test
    fun `words follow the number`() {
        val drafts = R.string.collect_drafts_count
        assertEquals(listOf("0 drafts", "1 draft", "2 drafts"), (0..2).map { english.words(drafts, "n" to it) })
        assertEquals("১টি খসড়া", bangla.words(drafts, "n" to 1))
        assertEquals("Nothing found", english.words(R.string.common_results, "n" to 0))
    }

    @Test
    fun `apostrophes and quotation marks come through`() {
        assertEquals("Don't add", english.words(R.string.fill_add_no))
        assertEquals("To confirm, type “x”", english.words(R.string.common_type_to_confirm, "text" to "x"))
    }

    @Test
    fun `codes find their words, and unknown ones do not`() {
        assertEquals("This PIN is not right. Check it and enter it again.", english.wordsFor("device", "wrong_pin"))
        assertTrue(bangla.wordsFor("errors", "unknown")!!.contains("অ্যাডমিন"))
        assertNull(english.wordsFor("device", "no_such_code"))
    }

    @Test
    fun `the app does not speak of pages to load again`() {
        val told = listOf("device_unexpected", "errors_unknown", "fill_camera_denied").map { english.words(id(it)) }
        assertTrue(told.none { "browser" in it || "page" in it })
    }

    @Test
    fun `every message can be read and fills in the same names in both languages`() {
        val names = R.string::class.java.fields.filter { it.type == Int::class.java }.map { it.name }
        assertTrue(names.size > 900)
        for (name in names) {
            val (inEnglish, inBangla) = listOf(english, bangla).map { MessageFormat(it.getString(id(name))) }
            assertEquals(name, inEnglish.argumentNames, inBangla.argumentNames)
        }
    }

    private fun tooBig(context: android.content.Context) =
        context.words(R.string.common_file_too_big, "name" to "a'b {c}", "size" to context.formats.bytes(84_000))

    private fun id(name: String): Int = R.string::class.java.getField(name).getInt(null)
}
