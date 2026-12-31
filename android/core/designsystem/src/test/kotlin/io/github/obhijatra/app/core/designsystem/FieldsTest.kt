// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem

import android.graphics.Rect
import android.view.View
import android.view.autofill.AutofillManager
import android.view.autofill.AutofillValue
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.semantics.getOrNull
import androidx.compose.ui.test.ComposeUiTest
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.assert
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performImeAction
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.v2.runComposeUiTest
import androidx.compose.ui.text.input.KeyboardType
import org.junit.Assert.assertEquals
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.Implementation
import org.robolectric.annotation.Implements
import org.robolectric.shadows.ShadowAutofillManager

/** Fields and the PIN pad: what is typed arrives, and what is wrong is said. */
@OptIn(ExperimentalTestApi::class)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36], qualifiers = "en-rGB-w360dp-h800dp-xhdpi")
class FieldsTest {
    private fun show(content: @Composable () -> Unit, check: ComposeUiTest.() -> Unit) = runComposeUiTest {
        setContent { DsTheme(content = content) }
        check()
    }

    @Test
    fun whatIsTypedArrives() {
        val state = TextFieldState()
        var done = 0
        show({ DsTextField(state, "Name of the well", onDone = { done++ }) }) {
            onNodeWithText("Name of the well").assert(hasSetTextAction()).performTextInput("পুরোনো নলকূপ")
            onNodeWithText("Name of the well").performImeAction()
            assertEquals("পুরোনো নলকূপ", state.text.toString())
            assertEquals(1, done)
        }
    }

    @Test
    fun anErrorBelongsToItsField() = show({
        DsTextField(TextFieldState("45"), "People", required = true, error = "Write 40 or less.")
    }) {
        onNodeWithText("People", substring = true)
            .assert(SemanticsMatcher.expectValue(SemanticsProperties.Error, "Write 40 or less."))
        onNodeWithText("People  Required").assertExists()
        onNodeWithContentDescription("Error: Write 40 or less.", useUnmergedTree = true).assertExists()
    }

    @Test
    fun aHiddenLabelIsStillHeard() = show({ DsTextField(TextFieldState(), "People", hideLabel = true) }) {
        onNodeWithText("People").assertDoesNotExist()
        onNode(SemanticsMatcher.expectValue(SemanticsProperties.HintText, "People")).assert(hasSetTextAction())
    }

    @Test
    fun charactersAreCountedNearTheLimit() {
        val state = TextFieldState("abc")
        show({ DsTextField(state, "Note", limit = 30) }) {
            onNodeWithText("characters left", substring = true).assertDoesNotExist()
            // One picture of two halves counts as one.
            onNodeWithText("Note").performTextInput("a".repeat(20) + "\uD83D\uDCA7")
            onNodeWithText("6 characters left").assertExists()
            onNodeWithText("Note").performTextInput("b".repeat(8))
            onNodeWithText("2 characters too many").assertExists()
        }
    }

    @Test
    fun aSecretIsHiddenUntilAsked() = show({ DsSecretField(TextFieldState("invented"), "Password") }) {
        fun isHidden() =
            onNodeWithText("Password").fetchSemanticsNode().config.getOrNull(SemanticsProperties.IsPasswordObfuscated)
        assertEquals(true, isHidden())
        onNodeWithContentDescription("Show password").performClick()
        assertEquals(false, isHidden())
        onNodeWithContentDescription("Hide password").assertExists()
    }

    @Test
    fun aSearchIsClearedAtOnce() {
        val state = TextFieldState()
        show({ DsSearchField(state, "Search households") }) {
            onNodeWithContentDescription("Clear").assertDoesNotExist()
            onNode(hasSetTextAction()).performTextInput("27")
            onNodeWithContentDescription("Clear").performClick()
            assertEquals("", state.text.toString())
        }
    }

    @Test
    @Config(shadows = [Autofill::class])
    fun nothingThatIsTypedIsTakenToAPasswordManager() {
        val masked = KeyboardOptions(keyboardType = KeyboardType.Password)
        Autofill.heard.clear()
        show({
            Column {
                DsTextField(TextFieldState(), "Name of the well")
                DsTextField(TextFieldState(), "Illness", keyboard = masked)
                DsSecretField(TextFieldState(), "PIN", digits = true)
                DsSearchField(TextFieldState(), "Search households")
            }
        }) {
            val boxes = onAllNodes(hasSetTextAction())
            listOf("Three Palms", "invented", "483920", "27").forEachIndexed { i, text ->
                boxes[i].performClick()
                boxes[i].performTextInput(text)
            }
            waitForIdle()
            assertEquals(emptyList<String>(), Autofill.heard)
        }
    }

    @Test
    fun thePinPadTellsDigitsAndErases() {
        val digits = mutableListOf<Int>()
        var entered by mutableIntStateOf(0)
        var opened = 0
        show({
            DsPinPad(entered, {
                digits += it
                entered++
            }, { entered-- }, confirm = "Open", onConfirm = { opened++ })
        }) {
            onNodeWithContentDescription("Erase the last digit").assertIsNotEnabled()
            for (digit in listOf("4", "0", "9")) onNodeWithText(digit).performClick()
            onNodeWithContentDescription("3 of 6 digits entered").assertExists()
            onNodeWithContentDescription("Erase the last digit").performClick()
            onNodeWithContentDescription("2 of 6 digits entered").assertExists()
            onNodeWithContentDescription("Open").performClick()
            assertEquals(listOf(4, 0, 9), digits)
            assertEquals(1, opened)
        }
    }

    @Test
    @Config(qualifiers = "bn-rBD-w360dp-h800dp-xhdpi")
    fun thePinPadSpeaksBangla() {
        var digit by mutableStateOf<Int?>(null)
        show({ Column { DsPinPad(8, { digit = it }, {}) } }) {
            onNodeWithText("৭").performClick()
            assertEquals(7, digit)
            onNodeWithContentDescription("৮", substring = true).assertExists()
        }
    }
}

/** The phone's autofill, which hears of every box that takes part and offers to keep what was typed there. */
@Implements(AutofillManager::class)
class Autofill : ShadowAutofillManager() {
    @Implementation
    fun notifyViewEntered(view: View, box: Int, bounds: Rect) {
        heard += "a box"
    }

    @Implementation
    fun notifyValueChanged(view: View, box: Int, value: AutofillValue) {
        heard += value.textValue.toString()
    }

    companion object {
        val heard = mutableListOf<String>()
    }
}
