// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.State
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveableStateHolder
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.TouchInjectionScope
import androidx.compose.ui.test.isRoot
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.test.swipe
import androidx.compose.ui.test.swipeLeft
import androidx.compose.ui.test.swipeRight
import androidx.compose.ui.test.v2.runComposeUiTest
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleOwner
import androidx.lifecycle.LifecycleRegistry
import androidx.lifecycle.compose.LocalLifecycleOwner
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsTheme
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.engine.api.SavedRecord
import io.github.obhijatra.app.engine.api.SessionMode
import io.github.obhijatra.app.engine.api.SessionOptions
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.robolectric.annotation.Config

/** Whole ways through forms, pressed and typed as people do it. */
@Config(sdk = [36])
internal class JourneyTest : FormTest() {
    @Test
    fun `a whole form with every kind of question`() {
        TestPhone.allowPlace()
        val state = open(Household.form())
        show(state, TestPhone.with()) {
            sees("Read this out")
            next()
            type("Rahima Khatun")
            next()
            type("123")
            next()
            type("The river took the kitchen.")
            next()
            type("৩৩")
            next()
            complains("Enter a number from 1 to 30.")
            type("৫")
            next()
            type("1250.5")
            next()
            press(R.string.common_today)
            next()
            openList("Month")
            press("March")
            type("2019")
            next()
            type("1998")
            next()
            type("14:05")
            next()
            type("26/12/2026")
            type("9:30", field = 1)
            next()
            press("Tube well")
            next()
            press("Mobile phone")
            press("Bicycle")
            next()
            search("59", left = 2)
            press("Village 59")
            next()
            openList("In which month?")
            press("Rainwater")
            later(1_000)
            next()
            press(R.string.fill_rank_keep)
            next()
            ui.onNode(SemanticsMatcher.keyIsDefined(SemanticsActions.SetProgress))
                .performSemanticsAction(SemanticsActions.SetProgress) { assertTrue(it(7f)) }
            settle()
            next()
            press(R.string.fill_acknowledge)
            next()
            press(R.string.fill_photo_take)
            press("Click")
            next()
            press(R.string.fill_scan)
            press("Read")
            next()
            press(R.string.fill_place_use)
            later(100)
            sees(R.string.fill_place_recorded)
            next()
            val paper = state.view.page!!.questions.single()
            state.answers.giveFile(paper, "application/pdf", "land.pdf", { byteArrayOf(1, 2, 3).inputStream() })
            settle()
            next()
            press(R.string.fill_sign)
            ui.onNodeWithContentDescription(word(R.string.fill_sign_here)).performTouchInput { swipeRight() }
            settle()
            press(R.string.common_done)
            await { state.cover == null }
            next()
            next()
            press(R.string.fill_entry_add, "label" to "Household member")
            type("Karim")
            next()
            type("41")
            next()
            sees(R.string.fill_added_so_far, "n" to 1)
            press(R.string.fill_add_no)
            type("2")
            type("0", field = 1)
            press("No")
            next()
            sees(R.string.fill_no_problems)
            sees("Rahima Khatun · 123")
            press(R.string.fill_finalise)
            sees(R.string.fill_done_collect)
            press(R.string.common_close)
        }
        assertTrue(host.hasLeft)
        val xml = host.finished!!.xml
        val expected = listOf(
            "<head>Rahima Khatun</head>",
            "<house>123</house>",
            "<people>5</people>",
            "<rice>1250.5</rice>",
            "<moved>2019-03-01</moved>",
            "<built>1998-01-01</built>",
            "<water>tube</water>",
            "<goods>phone cycle</goods>",
            "<village>v58</village>",
            "<month>rain</month>",
            "<needs>phone cycle sewing</needs>",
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
        assertEquals(xml, emptyList<String>(), expected.filter { it !in xml })
        assertTrue("<start>14:05" in xml)
        // A photo, a document and a signature.
        assertEquals(3, host.files.size)
        assertEquals(host.files.keys, host.finished!!.files.map { it.name }.toSet())
    }

    private val two = TestForm()
        .ask("name", "What is your name?", "আপনার নাম কী?", rules = "required=\"true()\"")
        .ask("age", "How old are you?", "আপনার বয়স কত?", "int")

    @Test
    fun `back goes to the question before and at the first one asks`() {
        val state = open(two)
        show(state) {
            type("Rahima")
            next()
            back()
            sees("What is your name?")
            back()
            sees(R.string.android_form_leave_ask)
            press(R.string.common_continue)
            misses(R.string.android_form_leave_ask)
            assertFalse(host.hasLeft)
            back()
            press(R.string.fill_save_draft)
            assertTrue(host.hasLeft)
            assertTrue("<name>Rahima</name>" in host.drafts.last().xml)
        }
    }

    @Test
    fun `a finger leads from question to question for those who want that`() {
        val state = open(two)
        val rahima = "Rahima"
        runComposeUiTest {
            setContent { FormFiller(state, swipes = true) }
            val person = Walk(this, state).apply { settle() }
            person.type(rahima)
            val page = onNode(isRoot())

            fun swipe(gesture: TouchInjectionScope.() -> Unit) {
                page.performTouchInput(gesture)
                person.settle()
            }
            // Down the page is not across, and neither is a short way.
            swipe { swipe(center, center + Offset(-150f, 400f)) }
            swipe { swipe(center, center + Offset(-60f, 0f)) }
            person.sees("What is your name?")
            swipe { swipeLeft() }
            person.sees("How old are you?")
            swipe { swipeRight() }
            person.sees("What is your name?")
            // Nothing lies before the first question, and nobody means to leave with this.
            swipe { swipeRight() }
            person.sees("What is your name?")
            person.misses(R.string.android_form_leave_ask)
        }
        assertFalse(host.hasLeft)
    }

    @Test
    fun `the app around the form says what comes after it`() {
        val state = open(two)
        val pressed = mutableListOf<String>()
        val after = AfterFinishing("Finished and ready", "It is sent by itself.") {
            DsButton("Another one", { pressed += "another" })
            DsButton("To the forms", { pressed += "forms" })
        }
        runComposeUiTest {
            setContent { FormFiller(state, subtitle = "Household 12", afterFinishing = after) }
            val person = Walk(this, state).apply { settle() }
            person.sees("Household 12")
            person.type("Rahima")
            person.next()
            person.next()
            person.press(R.string.fill_finalise)
            person.sees("Finished and ready")
            person.sees("It is sent by itself.")
            person.misses(R.string.common_close)
            person.press("Another one")
            person.press("To the forms")
        }
        assertEquals(listOf("another", "forms"), pressed)
    }

    @Test
    fun `a form that was only looked at leaves nothing behind`() {
        val state = open(two)
        show(state) {
            back()
            assertTrue(host.hasLeft)
            assertTrue(host.drafts.isEmpty())
        }
    }

    @Test
    fun `a draft can be thrown away`() {
        val state = open(two)
        show(state) {
            type("Rahima")
            menu()
            press(R.string.fill_discard)
            press(R.string.fill_discard_yes)
            assertTrue(host.isDiscarded)
            assertTrue(host.hasLeft)
        }
    }

    @Test
    fun `turning the phone loses nothing`() {
        val state = open(two)
        val isThere = mutableStateOf(true)
        runComposeUiTest {
            setContent {
                // As with a real turn, the screen is built anew, and only what was meant to be kept comes back.
                val kept = rememberSaveableStateHolder()
                if (isThere.value) kept.SaveableStateProvider("screen") { DsTheme { Filler(state, Phone()) } }
            }
            val walk = Walk(this, state)

            fun turn() {
                isThere.value = false
                walk.settle()
                isThere.value = true
                walk.settle()
            }
            walk.settle()
            walk.type("Rah")
            turn()
            walk.sees("Rah")
            walk.menu()
            turn()
            walk.sees(R.string.fill_contents)
            walk.press(R.string.fill_contents)
            turn()
            walk.sees("How old are you?")
            walk.back()
            walk.sees("Rah")
        }
    }

    @Test
    fun `another language keeps what is half typed`() {
        val state = open(two)
        show(state) {
            type("Rahima")
            menu()
            press(R.string.fill_form_language)
            press("বাংলা")
            sees("আপনার নাম কী?")
            sees("Rahima")
            assertEquals(listOf("বাংলা (bn)"), host.languages)
        }
    }

    @Test
    fun `everything is saved when the app goes out of sight`() {
        val state = open(two)
        val owner = object : LifecycleOwner {
            override val lifecycle = LifecycleRegistry(this).apply { currentState = Lifecycle.State.RESUMED }
        }
        runComposeUiTest {
            setContent {
                CompositionLocalProvider(LocalLifecycleOwner provides owner) { DsTheme { Filler(state, Phone()) } }
            }
            val walk = Walk(this, state)
            walk.settle()
            walk.type("Rahima")
            runOnUiThread { owner.lifecycle.handleLifecycleEvent(Lifecycle.Event.ON_STOP) }
            until { host.drafts.isNotEmpty() }
            assertTrue("<name>Rahima</name>" in host.drafts.last().xml)
        }
    }

    @Test
    fun `entries can be deleted and put back`() {
        val state = open(
            TestForm().repeat("member", "Household member", "খানার সদস্য") { ask("name", "Name", "নাম") }
        )
        show(state) {
            press(R.string.fill_entry_add, "label" to "Household member")
            type("Rahima")
            next()
            press(R.string.fill_add_no)
            back()
            back()
            sees(R.string.fill_entry_complete, "n" to 1)
            sign(R.string.fill_entry_options, "title" to "Household member 1")
            press(R.string.fill_entry_delete, "title" to "Household member 1")
            press(R.string.fill_entry_remove)
            sees(R.string.fill_entries_none)
            press(R.string.common_undo)
            sees("Rahima")
        }
    }

    @Test
    fun `a correction is about what the office asked for`() {
        val form = two
        val first = open(form)
        show(first) {
            type("Rahima")
            next()
            type("42")
            next()
            press(R.string.fill_finalise)
        }
        val record = SavedRecord(host.finished!!.xml, emptyList())
        host.hasLeft = false
        val state =
            open(
                form,
                SessionOptions(SessionMode.EDIT, record = record),
                Correction("Is the age right?", "Farzana", listOf("age"))
            )
        show(state) {
            sees("Is the age right?")
            press("How old are you?")
            sees("Is the age right?")
            type("24")
            back()
            sees(R.string.fill_changed)
            press(R.string.fill_save_correction)
            sees(R.string.fill_done_correction)
        }
        assertTrue("<age>24</age>" in host.finished!!.xml)
        assertTrue("deprecatedID" in host.finished!!.xml)
    }
}
