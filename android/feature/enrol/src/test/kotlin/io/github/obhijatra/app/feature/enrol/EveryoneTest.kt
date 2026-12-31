// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import android.content.Context
import android.view.KeyEvent
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.assert
import androidx.compose.ui.test.isHeading
import androidx.compose.ui.test.onNodeWithText
import androidx.test.core.app.ApplicationProvider
import io.github.obhijatra.app.core.designsystem.testing.Keyboard
import io.github.obhijatra.app.core.designsystem.testing.ScreenReader
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.feature.enrol.Hand.Companion.WORK
import io.github.obhijatra.app.feature.enrol.Shell.Companion.NEW_PIN
import io.github.obhijatra.app.feature.enrol.Shell.Companion.OTHER_PIN
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** The way from the first start to the forms for somebody who hears the app or works with a keyboard alone. */
@OptIn(ExperimentalTestApi::class)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36], qualifiers = "en-rGB-w360dp-h800dp-xhdpi")
class EveryoneTest {
    private val calls = mutableListOf<String>()

    private fun said(id: Int, vararg values: Pair<String, Any>) =
        ApplicationProvider.getApplicationContext<Context>().words(id, *values)

    // ---- Hearing ----

    @Test
    fun eachStepSaysWhatItAsksFor() = inTheHand({ server.addForm("form-1") }) {
        val ear = ScreenReader(screen.mainClock, ::rest)

        fun press(id: Int) = ear.told { press(said(id)) }.filter { it.startsWith("screen") }

        assertEquals(listOf("screen: Join a server"), press(R.string.android_language_english))
        assertEquals(listOf("screen: Type the address and code"), press(R.string.collect_join_type))
        assertEquals(listOf("screen: Join a server"), press(R.string.common_back))
        assertEquals(listOf("screen: Obhijatra"), press(R.string.common_back))
        press(R.string.android_language_english)
        press(R.string.collect_join_type)
        write("Address of the server", "survey.example.org")
        write("Code", app.server.newCode(name = "Asim Pahar"))
        assertEquals("screen: Is this the right server?", press(R.string.common_continue).last())
        assertEquals("screen: Welcome, Asim Pahar", press(R.string.collect_compare_yes).last())
        assertEquals(listOf("screen: New PIN"), press(R.string.collect_pin_choose))

        enter(NEW_PIN)
        assertEquals(listOf("screen: The new PIN once more"), press(R.string.common_continue))
        enter(OTHER_PIN)
        val refused = ear.told { press(said(R.string.collect_pin_save)) }
        assertTrue("$refused", "live: Error: The two PINs are not the same. Enter this one again." in refused)
        enter(NEW_PIN)
        assertEquals("screen: Fetching your forms", press(R.string.collect_pin_save).last())
        assertEquals(listOf("screen: Your forms are here"), ear.told { pass(20_000) })

        press(R.string.collect_to_forms)
        assertTrue("screen: Enter your PIN" in ear.told { clock.waitFor { app.session.lock() }.also { rest() } })
    }

    /** The focus is there already, and what does not change is not said. */
    @Test
    fun theSameMistakeIsToldAgain() {
        var state by mutableStateOf(JoinTypeState(Samples.SECOND, typed(), typed()))
        val actions = object : JoinTypeActions {
            override fun back() = Unit

            override fun goOn() {
                state = state.copy(problem = "bad_code")
            }
        }
        shown({ JoinTypeScreen(state, actions) }) {
            val ear = ScreenReader(mainClock, ::waitForIdle)
            repeat(3) {
                val told = ear.told { press("Continue") }.last()
                assertTrue(told, told.startsWith("focus: This code is not complete."))
            }
        }
    }

    @Test
    fun eachWrongPINIsTold() {
        val asked = Samples(bangla = false).unlock
        var state by mutableStateOf(asked)
        shown({ UnlockScreen(state, recording(calls)) }) {
            val ear = ScreenReader(mainClock, ::waitForIdle)
            repeat(2) {
                ear.told { state = asked.copy(busy = true) }
                val told = ear.told { state = asked.copy(triesLeft = 9) }
                assertTrue("$told", "live: Error: This PIN is not right. Try again." in told)
            }
        }
    }

    /** The box shows what is wrong and gets the focus, and only one of the two is heard. */
    @Test
    fun eachWrongPINOfThatTimeIsToldOnce() {
        val asked = EarlierState(Samples(bangla = false).left, EarlierStage.PIN, typed("123789"))
        var state by mutableStateOf(asked)
        shown({ EarlierScreen(state, recording(calls)) }) {
            val ear = ScreenReader(mainClock, ::waitForIdle)
            repeat(3) {
                val told = ear.told {
                    state = asked.copy(busy = true)
                    waitForIdle()
                    mainClock.advanceTimeBy(500)
                    runOnIdle { state = asked.copy(wrongPin = "wrong_pin") }
                }.filter { said(R.string.common_error_prefix) in it }
                assertEquals("$told", 1, told.size)
                assertTrue("$told", told.single().startsWith("focus: "))
            }
        }
    }

    /** Not each second: how much is left stands on the screen. */
    @Test
    fun thatTheKeysWaitIsToldOnce() {
        val asked = Samples(bangla = false).unlock
        var state by mutableStateOf(asked)
        shown({ UnlockScreen(state, recording(calls)) }) {
            val ear = ScreenReader(mainClock, ::waitForIdle)
            val wait = "live: There were several wrong tries. You can try again in 0:30."
            val told = ear.told { state = asked.copy(triesLeft = 6, waitMs = 30_000) }
            assertEquals("$told", 1, told.count { it == wait })
            assertEquals(emptyList<String>(), ear.told { state = state.copy(waitMs = 29_000) })
        }
    }

    /** One of the two is never the language of the phone. */
    @Test
    fun bothLanguagesAreReadWithTheirOwnVoice() = shown({ LanguageScreen {} }) {
        fun voices(words: String) = onNodeWithText(words, useUnmergedTree = true).fetchSemanticsNode()
            .config[SemanticsProperties.Text].flatMap { it.spanStyles }.flatMap { it.item.localeList.orEmpty() }
            .map { it.toLanguageTag() }
        for (words in listOf("একটি ভাষা বেছে নিন", "বাংলা")) assertEquals(listOf("bn-BD"), voices(words))
        for (words in listOf("Choose a language", "English")) assertEquals(listOf("en-GB"), voices(words))
        for (question in listOf("একটি ভাষা বেছে নিন", "Choose a language")) onNodeWithText(question).assert(isHeading())
    }

    // ---- With a keyboard alone ----

    /** Every step, on the smallest screen with the largest letters: what has the focus must be seen as well. */
    private fun joinsByKeys(language: Int) = inTheHand({ server.addForm("form-1") }) {
        val keys = Keyboard(screen, ::rest)
        keys.choose(said(language))
        keys.choose(said(R.string.collect_join_type))
        keys.goTo(said(R.string.collect_server_address))
        keys.type("survey.example.org")
        // The key that goes on leads to the code, and a mistake back to it.
        keys.press(KeyEvent.KEYCODE_ENTER)
        assertTrue(keys.focused.orEmpty(), said(R.string.collect_code) in keys.focused.orEmpty())
        keys.press(KeyEvent.KEYCODE_ENTER)
        assertTrue(keys.focused.orEmpty(), said(R.string.device_bad_code) in keys.focused.orEmpty())
        keys.type(app.server.newCode(name = "Asim Pahar"))
        keys.press(KeyEvent.KEYCODE_ENTER)
        keys.choose(said(R.string.collect_compare_yes))
        keys.choose(said(R.string.collect_pin_choose))
        repeat(2) {
            keys.type(NEW_PIN)
            keys.press(KeyEvent.KEYCODE_ENTER)
        }
        pass(20_000)
        keys.choose(said(R.string.collect_to_forms))
        sees(WORK)

        clock.waitFor { app.session.lock() }
        rest()
        keys.type(OTHER_PIN)
        keys.press(KeyEvent.KEYCODE_ENTER)
        screen.assertSaid(said(R.string.collect_pin_wrong))
        keys.type(NEW_PIN)
        keys.press(KeyEvent.KEYCODE_ENTER)
        sees(WORK)
    }

    @Test
    @Config(qualifiers = "en-rGB-w320dp-h470dp-xhdpi", fontScale = 2f)
    fun aKeyboardAloneLeadsToTheForms() = joinsByKeys(R.string.android_language_english)

    @Test
    @Config(qualifiers = "bn-rBD-w320dp-h470dp-xhdpi", fontScale = 2f)
    fun aKeyboardAloneLeadsToTheFormsInBangla() = joinsByKeys(R.string.android_language_bangla)
}
