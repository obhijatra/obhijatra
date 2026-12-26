// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.lock

import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputConnection
import androidx.activity.ComponentActivity
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.ViewRootForTest
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.test.junit4.v2.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.performClick
import androidx.test.ext.junit.runners.AndroidJUnit4
import org.junit.Assert.assertEquals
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

    /** How much is heard while a keyboard does this. */
    private fun heardBy(type: InputConnection.() -> Unit): Int {
        val before = heard
        val view = (compose.onNodeWithTag("field").fetchSemanticsNode().root as ViewRootForTest).view
        compose.runOnUiThread { view.onCreateInputConnection(EditorInfo())!!.type() }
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
}
