// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.lock

import android.view.KeyEvent
import android.view.MotionEvent
import android.view.View
import android.view.ViewGroup
import android.view.Window
import android.view.accessibility.AccessibilityEvent
import android.view.inspector.WindowInspector
import androidx.compose.ui.window.DialogWindowProvider

/**
 * Calls [onUse] for what the activity itself does not hear about: touches and keys in dialogs and sheets, which are
 * windows of their own, and what somebody does with a screen reader, which presses and moves without any touch.
 */
internal class NoticesUse(private val onUse: () -> Unit) {
    private val reader = object : View.AccessibilityDelegate() {
        override fun onRequestSendAccessibilityEvent(host: ViewGroup, child: View, event: AccessibilityEvent): Boolean {
            // Others tell only that something on the screen has changed by itself.
            if (event.eventType in BY_PEOPLE) onUse()
            return super.onRequestSendAccessibilityEvent(host, child, event)
        }
    }

    /** For the window of the activity. */
    fun follow(window: Window) = window.decorView.setAccessibilityDelegate(reader)

    /** When a window loses the focus, another one may have come over it. Nothing else tells that it is there. */
    fun lookForDialogs() {
        for (root in WindowInspector.getGlobalWindowViews()) {
            val window = root.dialogWindow() ?: continue
            val own = window.callback
            if (own == null || own is Hearing) continue
            window.callback = Hearing(own)
            follow(window)
        }
    }

    private inner class Hearing(private val own: Window.Callback) : Window.Callback by own {
        override fun dispatchTouchEvent(event: MotionEvent?): Boolean {
            onUse()
            return own.dispatchTouchEvent(event)
        }

        override fun dispatchKeyEvent(event: KeyEvent?): Boolean {
            onUse()
            return own.dispatchKeyEvent(event)
        }

        override fun onWindowFocusChanged(hasFocus: Boolean) {
            own.onWindowFocusChanged(hasFocus)
            if (!hasFocus) lookForDialogs()
        }
    }

    private companion object {
        val BY_PEOPLE = setOf(
            AccessibilityEvent.TYPE_VIEW_ACCESSIBILITY_FOCUSED,
            AccessibilityEvent.TYPE_VIEW_CLICKED,
            AccessibilityEvent.TYPE_VIEW_LONG_CLICKED,
            AccessibilityEvent.TYPE_VIEW_SCROLLED
        )
    }
}

/** The window of a dialog of Compose: the content of such a window says itself which one it is. */
private fun View.dialogWindow(): Window? {
    val content = findViewById<ViewGroup>(android.R.id.content) ?: return null
    return (content.getChildAt(0) as? DialogWindowProvider)?.window
}
