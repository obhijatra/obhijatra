// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import android.app.Application
import android.content.Context
import android.content.res.Configuration
import android.os.LocaleList
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.errorWords
import io.github.obhijatra.app.core.strings.reasonWords
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.sync.device.DeviceError
import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

/** Whatever this phone or the server can say goes to people in words, in both languages. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36], application = Application::class)
class EveryErrorHasWordsTest {
    /** The protocol: the repository's own, or the one in the folder that OBHIJATRA_CONTRACTS names. */
    private val protocol =
        File(System.getProperty("OBHIJATRA_CONTRACTS") ?: "../../contracts", "osp-v1.md").readText()

    private fun codes(text: String, at: String) = Regex(at).findAll(text)
        .flatMap { CODE.findAll(it.groupValues[1]) }.map { it.groupValues[1] }.toSet()

    /** None of the [codes] gets only the [general] sentence, or one that is meant for the website. */
    private fun assertAll(codes: Set<String>, general: Int, words: Context.(String) -> String) {
        val wrong = listOf("en-GB", "bn-BD").flatMap { language ->
            val shown = Configuration().apply { setLocales(LocaleList.forLanguageTags(language)) }
            val context = RuntimeEnvironment.getApplication().createConfigurationContext(shown)
            codes.map { it to context.words(it) }
                .filter { (_, said) -> said == context.words(general) || FOR_THE_WEBSITE.containsMatchIn(said) }
        }
        assertEquals(emptyList<Pair<String, String>>(), wrong)
    }

    @Test
    fun `what goes wrong on this phone`() {
        val codes = DeviceError.Code.entries.map { it.key }.toSet()
        for (triesAgain in listOf(true, false)) {
            assertAll(codes, R.string.errors_unknown) { errorWords(it, triesAgain) }
        }
    }

    @Test
    fun `what the server answers instead of doing what it was asked`() {
        val codes = codes(protocol, "`[45]\\d\\d` ((?:(?:, )?`[a-z_]+`)+)") +
            codes(protocol, "(`[a-z_]+`) \\(`[45]\\d\\d`")
        assertTrue("$codes", codes.containsAll(listOf("too_fast", "code_invalid", "limit_invalid", "too_long")))
        assertAll(codes, R.string.errors_unknown) { errorWords(it) }
        // A record that was put off with one of these is still on its way, and nobody has to do anything about it.
        assertAll(codes, R.string.device_reason_unknown) { reasonWords(it, waiting = true) }
    }

    @Test
    fun `why the server or the office did not simply take a record`() {
        val tables = protocol.substringAfter("Reasons with `quarantined`").substringBefore("### Rules on the server")
        val codes = codes(tables, "(?m)^\\| (`[^|]+) \\|") + setOf("conflict", "deleted")
        assertTrue("$codes", codes.containsAll(listOf("access_lost", "account_disabled", "hash_conflict")))
        assertAll(codes, R.string.device_reason_unknown) { reasonWords(it, waiting = false) }
    }

    private companion object {
        val CODE = Regex("`([a-z_]+)`")
        val FOR_THE_WEBSITE =
            Regex("browser|\\btab\\b|\\bpage\\b|website|ব্রাউজার|পাতা|ট্যাব|ওয়েবসাইট", RegexOption.IGNORE_CASE)
    }
}
