// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import android.view.KeyEvent
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.semantics.SemanticsPropertyKey
import io.github.obhijatra.app.core.designsystem.testing.Keyboard
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.engine.api.SessionOptions
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

/** A whole form in the hands of somebody with a keyboard alone, on the smallest screen with the largest letters. */
@Config(sdk = [36], qualifiers = "en-rGB-w320dp-h470dp-xhdpi", fontScale = 2f)
internal class WithoutTouchTest : FormTest() {
    /** Answers a question of each kind with the keys, in the order of [Household]. */
    private fun Walk.fills(keys: Keyboard) {
        /** The words of a question may be the name of what answers it, too. */
        fun find(words: String, what: SemanticsPropertyKey<*>) {
            val stops = mutableListOf<String?>()

            fun isThere() = what in keys.focus()!!.config &&
                (if (what == SemanticsActions.OnClick) "$words, " in "${keys.focused}, " else words in keys.focused!!)
            while (!isThere()) {
                keys.press(KeyEvent.KEYCODE_TAB)
                stops += keys.focused
                assertTrue("The keyboard never comes to a box called \"$words\" but to $stops.", stops.size < 60)
            }
        }

        fun choose(words: String) {
            find(words, SemanticsActions.OnClick)
            keys.press(KeyEvent.KEYCODE_ENTER)
        }

        fun choose(id: Int, vararg values: Pair<String, Any>) = choose(word(id, *values))

        fun next() {
            val before = state.view.key
            choose(R.string.common_next)
            assertTrue("The form stayed at $before.", state.view.key != before)
        }

        /** Goes to a box and types there. */
        fun type(label: String, text: String) {
            find(label, SemanticsActions.SetText)
            keys.type(text)
        }

        /** Nothing that fills the screen has something that the keys do not reach. */
        fun reachesAll() = assertEquals(emptyList<String>(), keys.missed())

        /** Where the next key goes on. */
        fun isAt(words: String) = assertTrue("$words, not ${keys.focused}", words in keys.focused.orEmpty())

        fun String.said() = RuntimeEnvironment.getApplication().formats.digits(this)

        next()
        type(say("head of the household", "খানার প্রধানের নাম"), "Rahima Khatun")
        // "Enter" goes on from a box, as "next" does on the phone's own keyboard.
        keys.press(KeyEvent.KEYCODE_ENTER)
        type(say("House number", "বাড়ির নম্বর"), "123")
        next()
        type(say("What has changed", "কী বদলেছে"), "The river")
        next()
        type(say("How many people", "কতজন মানুষ"), "33")
        choose(R.string.common_next)
        complains("Enter a number from 1 to 30.")
        keys.press(KeyEvent.KEYCODE_DEL, KeyEvent.KEYCODE_DEL)
        keys.type("5")
        next()
        type(say("How much rice", "কত চাল"), "1250.5")
        next()
        choose(R.string.common_date_choose)
        choose(R.string.common_month_previous)
        keys.press(KeyEvent.KEYCODE_ESCAPE)
        isAt(word(R.string.common_date_choose))
        choose(R.string.common_today)
        isAt(word(R.string.common_today))
        next()
        choose(word(R.string.common_month))
        choose(say("March", "মার্চ"))
        isAt(word(R.string.common_month))
        type(word(R.string.common_year), "2019")
        next()
        type(word(R.string.common_year), "1998")
        next()
        choose(R.string.fill_time_choose)
        keys.goTo("14".said())
        keys.press(KeyEvent.KEYCODE_ENTER)
        choose("05".said())
        choose(R.string.common_done)
        isAt(word(R.string.fill_time_choose))
        next()
        type(word(R.string.fill_date), "26/12/2026")
        keys.press(KeyEvent.KEYCODE_ENTER)
        type(word(R.string.fill_time), "9:30")
        next()
        choose(say("Tube well", "নলকূপ"))
        next()
        choose(say("Mobile phone", "মোবাইল ফোন"))
        choose(say("Bicycle", "সাইকেল"))
        next()
        keys.goTo(word(R.string.fill_choice_search))
        keys.type("59")
        later(1_000)
        await {
            ui.mainClock.advanceTimeBy(100)
            state.searches.listed(state.view.page!!.questions.single()).size < 5
        }
        choose(say("Village 59", "গ্রাম 59"))
        next()
        choose(say("In which month?", "কোন মাসে?"))
        reachesAll()
        choose(say("Rainwater", "বৃষ্টির পানি"))
        later(1_000)
        isAt(say("In which month?", "কোন মাসে?"))
        next()
        choose(
            word(R.string.fill_rank_place, "label" to say("Sewing machine", "সেলাই মেশিন")) + ": " +
                word(R.string.fill_not_answered)
        )
        choose("1".said())
        isAt(word(R.string.fill_rank_place, "label" to say("Sewing machine", "সেলাই মেশিন")) + ": " + "1".said())
        next()
        keys.goTo(word(R.string.fill_slider_empty))
        keys.press(KeyEvent.KEYCODE_DPAD_RIGHT, KeyEvent.KEYCODE_DPAD_RIGHT)
        next()
        choose(R.string.fill_acknowledge)
        next()
        choose(R.string.fill_photo_take)
        reachesAll()
        choose("Click")
        await { !state.answers.isKeeping(state.view.page!!.questions.single().id) }
        isAt(say("Take a photo of the well", "নলকূপের একটি ছবি তুলুন"))
        next()
        choose(R.string.fill_scan)
        reachesAll()
        choose("Read")
        isAt(say("Scan the card", "কার্ডটি স্ক্যান করুন"))
        next()
        choose(R.string.fill_place_use)
        later(100)
        sees(R.string.fill_place_recorded)
        isAt(say("Record the location of this household", "এই খানার অবস্থান নিন"))
        next()
        next()
        choose(R.string.fill_sign)
        reachesAll()
        type(word(R.string.fill_sign_typed), "Rahima")
        choose(R.string.common_done)
        await { state.cover == null }
        isAt(say("Please sign here", "এখানে সই করুন"))
        next()
        next()
        choose(R.string.fill_entry_add, "label" to say("Household member", "খানার সদস্য"))
        type(say("Name", "নাম"), "Karim")
        keys.press(KeyEvent.KEYCODE_ENTER)
        type(say("Age", "বয়স"), "41")
        keys.press(KeyEvent.KEYCODE_ENTER)
        sees(R.string.fill_added_so_far, "n" to 1)
        isAt(word(R.string.fill_add_no))
        choose(R.string.fill_add_no)
        type(say("Cows", "গরু"), "2")
        keys.press(KeyEvent.KEYCODE_ENTER)
        type(say("Goats", "ছাগল"), "0")
        keys.press(KeyEvent.KEYCODE_ENTER)
        // The last box of the page: "Enter" goes on to what follows, and never to the button that closes the form.
        isAt(say("Yes", "হ্যাঁ"))
        choose(say("No", "না"))
        next()
        isAt(word(R.string.fill_end))
        reachesAll()
        choose(R.string.fill_finalise)
        await { state.view.stand == Stand.FINISHED }
        choose(R.string.common_close)
    }

    private fun fill(language: String) {
        val state = open(Household.form(), SessionOptions(language = language))
        TestPhone.allowPlace()
        show(state, TestPhone.with()) { fills(Keyboard(ui, ::settle)) }
        val xml = host.finished?.xml.orEmpty()
        assertEquals(xml, emptyList<String>(), ANSWERS.filter { it !in xml })
        assertEquals("a photo and a signature", 2, host.files.size)
    }

    @Test
    fun `a whole form with every kind of question`() = fill("en")

    @Test
    @Config(qualifiers = "bn-rBD-w320dp-h470dp-xhdpi")
    fun `a whole form with every kind of question in Bangla`() = fill("bn")

    private companion object {
        val ANSWERS = listOf(
            "<head>Rahima Khatun</head>",
            "<house>123</house>",
            "<story>The river</story>",
            "<people>5</people>",
            "<rice>1250.5</rice>",
            "<moved>2019-03-01</moved>",
            "<built>1998-01-01</built>",
            "<start>14:05",
            "<meeting>2026-12-26T09:30",
            "<water>tube</water>",
            "<goods>phone cycle</goods>",
            "<village>v58</village>",
            "<month>rain</month>",
            "<needs>sewing phone cycle</needs>",
            // From the middle of the scale, two steps on.
            "<health>7</health>",
            "<consent>OK</consent>",
            "<card>HH-0101</card>",
            "<place>25.3287123 89.5431456 21.0 4.0</place>",
            "<name>Karim</name>",
            "<age>41</age>",
            "<cows>2</cows>",
            "<goats>0</goats>",
            "<sold>no</sold>"
        )
    }
}
