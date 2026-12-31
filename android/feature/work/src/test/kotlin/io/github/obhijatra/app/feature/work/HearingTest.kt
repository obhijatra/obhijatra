// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.ComposeUiTest
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.performTextInput
import io.github.obhijatra.app.core.designsystem.testing.ScreenReader
import io.github.obhijatra.app.core.strings.Language
import io.github.obhijatra.app.core.strings.R
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** What somebody hears who does not look at the screen. */
@OptIn(ExperimentalTestApi::class)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36])
class HearingTest {
    private fun ComposeUiTest.listens() = ScreenReader(mainClock, ::waitForIdle)

    @Test
    fun `that everything has been sent is said, though nobody presses anything`() {
        var frame by mutableStateOf(frame(WAITING.copy(connection = Connection.GOOD)))
        onScreen({ FormsScreen(home(), frame, FrameActions()) }) {
            val told = listens().told {
                frame = frame()
                repeat(20) {
                    mainClock.advanceTimeBy(100)
                    waitForIdle()
                }
            }
            assertEquals(listOf("live: ${said(R.string.collect_line_sent)}"), told)
        }
    }

    @Test
    fun `a search without a hit is told`() {
        val forms = (1..9).map { form("$it", WELLS, version = "$it") }
        onScreen({ FormsScreen(home(page = FormsPage(forms = forms)), frame(), FrameActions()) }) {
            val told = listens().told { onNode(hasSetTextAction()).performTextInput("wells and waterr") }
            assertTrue("$told", "live: ${said(R.string.collect_forms_none_found)}" in told)
        }
    }

    @Test
    fun `each mistake in a new PIN is told once, and the same one again`() {
        var state by mutableStateOf(ChangePinState())
        var fault: PinFault = PinFault.OldMissing
        val actions = ChangePinActions(change = { _, _, _ -> state = state.copy(busy = true, fault = null) })
        onScreen({ ChangePinScreen(state, actions) }) {
            val ear = listens()
            for (next in listOf(PinFault.OldMissing, PinFault.TooShort, PinFault.NotTheSame, PinFault.OldWrong(4))) {
                fault = next
                repeat(2) {
                    val told = ear.told {
                        press(said(R.string.collect_pin_change))
                        // Only an old PIN is tried, which takes its time.
                        if (fault is PinFault.OldWrong) mainClock.advanceTimeBy(500)
                        state = state.copy(busy = false, fault = fault, refused = state.refused + 1)
                    }
                    val mistakes = told.filter { said(R.string.common_error_prefix) in it }
                    assertEquals("$next, $told", 1, mistakes.size)
                    assertTrue("$next, $told", mistakes.single().startsWith("focus: "))
                }
            }
        }
    }

    @Test
    fun `the name of each language is read with the voice for it`() {
        onScreen({ SettingsScreen(SettingsState(Language.ENGLISH), SettingsActions()) }) {
            press(said(R.string.common_language))
            for (language in Language.entries) assertEquals(listOf(language.tag), voicesOf(said(language.ownName)))
        }
    }

    private fun ComposeUiTest.voicesOf(words: String): List<String> =
        onAllNodes(hasText(words), useUnmergedTree = true).fetchSemanticsNodes().last()
            .config[SemanticsProperties.Text]
            .flatMap { it.spanStyles }.flatMap { it.item.localeList.orEmpty() }.map { it.toLanguageTag() }
}
