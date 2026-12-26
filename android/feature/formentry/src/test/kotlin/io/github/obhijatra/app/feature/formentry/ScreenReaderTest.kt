// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.assert
import androidx.compose.ui.test.assertIsNotSelected
import androidx.compose.ui.test.assertIsOn
import androidx.compose.ui.test.assertIsSelected
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.isFocused
import androidx.compose.ui.test.isHeading
import androidx.compose.ui.test.isSelectable
import androidx.compose.ui.test.isToggleable
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performImeAction
import io.github.obhijatra.app.core.strings.R
import org.junit.Assert.assertTrue
import org.junit.Test
import org.robolectric.annotation.Config

/** What people hear who use the app with a screen reader, and where they are after each step. */
@Config(sdk = [36])
internal class ScreenReaderTest : FormTest() {
    private fun Walk.focusIsOn(text: String) =
        ui.onNode(isFocused()).assert(hasText(text, substring = true) or hasContentDescription(text, substring = true))

    @Test
    fun `each question begins with its words`() {
        val state = open(Household.form())
        show(state) {
            goTo("people")
            focusIsOn("How many people usually live here?")
            ui.onNode(isHeading() and hasText("How many people", substring = true))
                .assert(hasText(word(R.string.common_required), substring = true))
            goTo("animals")
            focusIsOn("Animals")
        }
    }

    @Test
    fun `a mistake is where the focus is`() {
        val state = open(Household.form())
        show(state) {
            goTo("people")
            type("99")
            next()
            ui.onNode(isFocused() and hasSetTextAction()).assert(
                SemanticsMatcher.keyIsDefined(SemanticsProperties.Error)
            )
            goTo("water")
            next()
            focusIsOn(word(R.string.fill_answer_missing))
            goTo("animals")
            next()
            focusIsOn(word(R.string.common_fix_problems, "n" to 2))
            press("Goats")
            ui.onNode(isFocused() and hasSetTextAction()).assertExists()
        }
    }

    @Test
    fun `a mistake at the end leads to its question`() {
        val state = open(Household.form())
        show(state) {
            state.goToEnd()
            settle()
            press(R.string.fill_finalise)
            focusIsOn(word(R.string.common_fix_problems, "n" to 6))
            press("How many people usually live here?")
            ui.onNode(isFocused() and hasSetTextAction()).assertExists()
            complains(word(R.string.fill_answer_missing))
        }
    }

    @Test
    fun `choices say what they are and whether they are chosen`() {
        val state = open(Household.form())
        show(state) {
            goTo("water")
            ui.onNode(hasText("Tube well") and isSelectable()).assertIsNotSelected().performClick()
            settle()
            ui.onNode(hasText("Tube well") and isSelectable()).assertIsSelected()
            goTo("goods")
            press("Bicycle")
            ui.onNode(hasText("Bicycle") and isToggleable()).assertIsOn()
        }
    }

    @Test
    fun `only the rows that are seen exist`() {
        val many = Array(3_000) { Triple("v$it", "Village ${it + 1}", "গ্রাম ${it + 1}") }
        val state = open(TestForm().choose("village", "Which village?", "কোন গ্রাম?", *many))
        show(state) {
            assertTrue(ui.onAllNodes(isSelectable()).fetchSemanticsNodes().size < 30)
            // "Village 2999", and the one after it, whose value in the form is v2999.
            search("2999", left = 2)
            press("Village 2999")
            sees(R.string.fill_chosen)
        }
    }

    @Test
    fun `letters go on being typed from question to question`() {
        val state = open(TestForm().ask("a", "First", "প্রথম").ask("b", "Second", "দ্বিতীয়"))
        show(state) {
            type("One")
            ui.onNode(hasSetTextAction()).performImeAction()
            settle()
            sees("Second")
        }
    }
}
