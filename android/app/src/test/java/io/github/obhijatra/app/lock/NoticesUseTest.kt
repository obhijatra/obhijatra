// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.lock

import android.view.KeyEvent
import android.view.MotionEvent
import android.view.View
import android.view.Window
import android.view.accessibility.AccessibilityEvent
import android.view.accessibility.AccessibilityManager
import android.view.inspector.WindowInspector
import androidx.activity.ComponentActivity
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.junit4.v2.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.window.DialogWindowProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import io.github.obhijatra.app.core.designsystem.DsDialog
import io.github.obhijatra.app.core.designsystem.DsSheet
import io.github.obhijatra.app.core.designsystem.DsTheme
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config

@RunWith(AndroidJUnit4::class)
@Config(sdk = [36])
class NoticesUseTest {
    @get:Rule
    val compose = createAndroidComposeRule<ComponentActivity>()
    private var used = 0
    private val notices = NoticesUse { used++ }
    private var isSheet by mutableStateOf(false)
    private var isQuestion by mutableStateOf(false)

    private fun touch() = MotionEvent.obtain(0, 0, MotionEvent.ACTION_DOWN, 1f, 1f, 0)

    /** The windows over the activity, the lowest first. */
    private fun dialogs(): List<Window> = WindowInspector.getGlobalWindowViews().mapNotNull { root ->
        val content = root.findViewById<android.view.ViewGroup>(android.R.id.content)
        (content?.getChildAt(0) as? DialogWindowProvider)?.window
    }

    private fun usesOf(what: () -> Unit): Int {
        used = 0
        compose.runOnUiThread(what)
        return used
    }

    private fun show() = compose.setContent {
        DsTheme {
            if (isSheet) DsSheet("Sheet", { isSheet = false }) {}
            if (isQuestion) DsDialog("Question", "Yes", { isQuestion = false }, {}) {}
        }
    }

    @Test
    fun aTouchInASheetAndInAQuestionOverItCounts() {
        show()
        isSheet = true
        compose.waitForIdle()
        compose.runOnUiThread { repeat(2) { notices.lookForDialogs() } }
        val sheet = dialogs().single()
        assertEquals(
            "heard once, however often it was looked for",
            1,
            usesOf { sheet.callback.dispatchTouchEvent(touch()) }
        )
        val key = KeyEvent(KeyEvent.ACTION_DOWN, KeyEvent.KEYCODE_TAB)
        assertEquals(1, usesOf { sheet.callback.dispatchKeyEvent(key) })

        isQuestion = true
        compose.waitForIdle()
        // As Android tells the window that lies under the new one.
        compose.runOnUiThread { sheet.callback.onWindowFocusChanged(false) }
        assertEquals(1, usesOf { dialogs().last().callback.dispatchTouchEvent(touch()) })
        compose.onNodeWithText("Yes").performClick()
        compose.waitForIdle()
        assertTrue("it works as before", !isQuestion && isSheet)
    }

    @Test
    fun whoeverUsesAScreenReaderIsThereAsWell() {
        show()
        shadowOf(compose.activity.getSystemService(AccessibilityManager::class.java)).setEnabled(true)
        compose.runOnUiThread { notices.follow(compose.activity.window) }
        val content = compose.activity.findViewById<View>(android.R.id.content)

        fun tell(type: Int) = usesOf { content.parent.requestSendAccessibilityEvent(content, AccessibilityEvent(type)) }
        assertEquals(1, tell(AccessibilityEvent.TYPE_VIEW_ACCESSIBILITY_FOCUSED))
        assertEquals(1, tell(AccessibilityEvent.TYPE_VIEW_CLICKED))
        assertEquals("a number that counts by itself", 0, tell(AccessibilityEvent.TYPE_WINDOW_CONTENT_CHANGED))
    }
}
