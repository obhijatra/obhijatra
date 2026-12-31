// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.strings

import android.content.Context
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** The word list in strings/README.md, for every text of the app. The website holds its own texts to the same list. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36])
class WordingTest {
    private val english = textsOf(contextIn("en-GB"))
    private val bangla = textsOf(contextIn("bn-BD-u-nu-beng"))

    private fun textsOf(context: Context) = R.string::class.java.fields
        .filter { it.type == Int::class.java }
        .associate { it.name to context.getString(it.getInt(null)) }

    private fun Map<String, String>.with(wrong: Regex) = filterValues { wrong.containsMatchIn(it) }

    private fun assertNone(wrong: Map<String, String>) = assertEquals(emptyMap<String, String>(), wrong)

    @Test
    fun `Bangla has one word and one spelling for one thing`() {
        assertTrue(bangla.size > 900)
        val avoided = listOf(
            "এখনও|ফরম|জিজ্ঞেস|রপ্তানি|আমদানি|আঙুলের ছাপ|সারসংক্ষেপ|প্রশাসক|তত্ত্বাবধায়ক",
            "কার্যালয়|লেখচিত্র|বাছুন|পুরনো|উপরে|প্রজেক্ট|ব্যবহারকারী|ভুক্তি|Android"
        )
        assertNone(bangla.with(Regex(avoided.joinToString("|"))))
    }

    @Test
    fun `Bangla speaks politely of people, also of nobody`() {
        val people = "(কেউ|সবাই|মানুষ|অন্যরাও?)"
        val plainVerb = "(পারে|পারবে|দেখে|দেখবে|পড়ে|পড়বে|দেয়|পায়|করে)"
        assertNone(bangla.with(Regex("$people (?:[^ ।,:]+ ){0,6}$plainVerb(?= না| কি না|[।,:]|$)")))
    }

    @Test
    fun `a button that a text names in quotation marks is called that, in both languages`() {
        val named = Regex("“([^“”{}]+)”")

        fun plain(label: String) = label.removeSuffix("…")
        val labels = english.entries.groupBy({ plain(it.value) }, { plain(bangla.getValue(it.key)) })
        val wrong = english
            // Those are about spreadsheets and other programs, and the app never shows them.
            .filterKeys { !it.startsWith("errors_") }
            .mapValues { (key, text) ->
                val inBangla = named.findAll(bangla.getValue(key)).map { it.groupValues[1] }.toSet()
                named.findAll(text).map { it.groupValues[1] }
                    .filter { it !in ELSEWHERE && labels[it].orEmpty().none { name -> name in inBangla } }
                    .toList()
            }
            .filterValues { it.isNotEmpty() }
        assertEquals(emptyMap<String, List<String>>(), wrong)
    }

    @Test
    fun `what the store and the sending say does not speak of a browser`() {
        val about = { texts: Map<String, String> -> texts.filterKeys { it.startsWith("device_") } }
        assertNone(about(english).with(Regex("browser|\\btab\\b|\\bpage\\b|website", RegexOption.IGNORE_CASE)))
        assertNone(about(bangla).with(Regex("ব্রাউজার|পাতা|ট্যাব|ওয়েবসাইট")))
    }

    private companion object {
        /** Buttons of other programs, in shared texts that only the website shows. */
        val ELSEWHERE =
            setOf("Add", "Add to Dock", "Add to Home Screen", "Add to Home screen", "Install", "Install app")
    }
}
