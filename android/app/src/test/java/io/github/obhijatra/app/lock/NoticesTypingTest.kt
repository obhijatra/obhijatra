// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.lock

import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputConnection
import androidx.activity.ComponentActivity
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.runtime.mutableStateOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.ViewRootForTest
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.test.junit4.v2.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.test.ext.junit.runners.AndroidJUnit4
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.annotation.Config

@RunWith(AndroidJUnit4::class)
@Config(sdk = [36], application = android.app.Application::class)
class NoticesTypingTest {
    @get:Rule
    val compose = createAndroidComposeRule<ComponentActivity>()
    private var heard = 0

    /** What a keyboard gets when it opens for the field, and what it is told. */
    private fun keyboard(info: EditorInfo = EditorInfo()): InputConnection {
        val view = (compose.onNodeWithTag("field").fetchSemanticsNode().root as ViewRootForTest).view
        return compose.runOnUiThread { view.onCreateInputConnection(info)!! }
    }

    /** How much is heard while a keyboard does this. */
    private fun heardBy(type: InputConnection.() -> Unit): Int {
        val before = heard
        val keyboard = keyboard()
        compose.runOnUiThread { keyboard.type() }
        compose.waitForIdle()
        return heard - before
    }

    @Test
    fun everyWayInWhichAKeyboardWritesIsHeard() {
        val text = TextFieldState()
        compose.setContent {
            NoticesTyping({ heard++ }) { BasicTextField(text, Modifier.testTag("field")) }
        }
        compose.onNodeWithTag("field").performClick()
        compose.waitForIdle()
        assertEquals("looking is not typing", 0, heard)
        assertEquals(1, heardBy { commitText("Rahim", 1) })
        assertEquals(1, heardBy { setComposingText("a", 1) })
        assertEquals("Rahima", text.text.toString())
        assertEquals(1, heardBy { deleteSurroundingText(1, 0) })
        assertEquals(0, heardBy { getTextBeforeCursor(5, 0) })
    }

    @Test
    fun theKeyboardIsAskedNotToLearnAnswers() {
        val kinds = listOf(
            KeyboardOptions.Default,
            KeyboardOptions(keyboardType = KeyboardType.Decimal, imeAction = ImeAction.Next),
            KeyboardOptions(keyboardType = KeyboardType.Uri, autoCorrectEnabled = false)
        )
        val kind = mutableStateOf(kinds.first())
        val text = TextFieldState()
        compose.setContent {
            NoticesTyping({}) { BasicTextField(text, Modifier.testTag("field"), keyboardOptions = kind.value) }
        }
        for (next in kinds) {
            kind.value = next
            compose.waitForIdle()
            compose.onNodeWithTag("field").performClick()
            compose.waitForIdle()
            val told = EditorInfo().also { keyboard(it) }.imeOptions
            assertNotEquals("$next: $told", 0, told and EditorInfo.IME_FLAG_NO_PERSONALIZED_LEARNING)
            // What the field itself asks for is still there.
            if (next.imeAction == ImeAction.Next) {
                assertEquals(EditorInfo.IME_ACTION_NEXT, told and EditorInfo.IME_MASK_ACTION)
            }
        }
    }
}
