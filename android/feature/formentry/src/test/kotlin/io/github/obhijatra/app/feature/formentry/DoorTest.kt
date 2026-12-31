// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.feature.formentry

import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.hasClickAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.v2.runComposeUiTest
import io.github.obhijatra.app.core.designsystem.DsTheme
import io.github.obhijatra.app.core.designsystem.testing.Look
import io.github.obhijatra.app.core.designsystem.testing.ScreenReader
import io.github.obhijatra.app.core.designsystem.testing.showIn
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.errorWords
import io.github.obhijatra.app.core.strings.words
import org.junit.Assert.assertEquals
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

/** What stands in the place of a form that is not open. */
@OptIn(ExperimentalTestApi::class)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36])
internal class DoorTest {
    private val done = mutableListOf<String>()

    @Composable
    private fun Refused(isBusy: Boolean = false) = FormNotOpen(
        words(R.string.collect_filling),
        words(R.string.collect_fill_failed),
        errorWords("form_not_ready", triesAgain = false),
        listOf(
            WayOn(words(R.string.collect_to_forms)) { done += "forms" },
            WayOn(words(R.string.collect_look_now), isBusy) { done += "look" }
        ),
        { done += "leave" }
    )

    /** What a form says that somebody made by hand, with a mistake in it. */
    @Composable
    private fun Broken() = FormNotOpen(
        words(R.string.collect_filling),
        words(R.string.collect_fill_failed),
        words(R.string.fill_open_broken),
        listOf(WayOn(words(R.string.collect_to_forms)) { done += "forms" }),
        { done += "leave" },
        details = "form_expression: /data/household/member/age > ="
    )

    private fun word(id: Int) = RuntimeEnvironment.getApplication().getString(id)

    @Test
    fun `everyone can read why a form does not open`() = Look.All.forEach { showIn(it, "not-open") { Refused() } }

    @Test
    fun `whoever hears the app is told that the form does not open`() = runComposeUiTest {
        var isRefused by mutableStateOf(false)
        setContent { DsTheme { if (isRefused) Refused() else FormOpening(words(R.string.collect_filling), {}) } }
        val ear = ScreenReader(mainClock, ::waitForIdle)
        assertEquals(listOf("screen: ${word(R.string.collect_fill_failed)}"), ear.told { isRefused = true })
    }

    @Test
    fun `whoever manages the form can be told which mistake it is`() {
        runComposeUiTest {
            setContent { DsTheme { Broken() } }
            onNodeWithText("form_expression", substring = true).assertDoesNotExist()
            onNodeWithText(word(R.string.fill_open_details)).performClick()
            onNodeWithText("form_expression: /data/household/member/age > =").assertExists()
        }
        for (look in listOf(Look.English, Look.Bangla, Look.BanglaSmallLarge, Look.Dark)) {
            showIn(look, "not-open-broken", before = {
                onNodeWithText(word(R.string.fill_open_details)).performClick()
            }) { Broken() }
        }
    }

    @Test
    fun `everything that can be done is a button`() = runComposeUiTest {
        setContent { DsTheme { Refused() } }
        onNode(hasText(word(R.string.collect_look_now)) and hasClickAction()).performClick()
        onNode(hasText(word(R.string.collect_to_forms)) and hasClickAction()).performClick()
        onNodeWithContentDescription(word(R.string.common_back)).performClick()
        assertEquals(listOf("look", "forms", "leave"), done)
    }

    @Test
    fun `nobody presses a button twice while it is at work`() = runComposeUiTest {
        setContent { DsTheme { Refused(isBusy = true) } }
        onNodeWithText(word(R.string.collect_look_now)).performClick()
        assertEquals(emptyList<String>(), done)
    }

    @Test
    fun `a form that opens at once shows no sign of work`() = runComposeUiTest {
        mainClock.autoAdvance = false
        setContent { DsTheme { FormOpening(word(R.string.collect_filling), {}) } }
        mainClock.advanceTimeBy(250)
        onNodeWithText(word(R.string.common_loading)).assertDoesNotExist()
        mainClock.advanceTimeBy(500)
        onNodeWithText(word(R.string.common_loading)).assertExists()
    }
}
