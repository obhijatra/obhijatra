// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.lock

import android.os.Build
import android.view.KeyEvent
import android.view.inputmethod.InputConnection
import android.view.inputmethod.InputConnectionWrapper
import android.view.inputmethod.TextAttribute
import androidx.annotation.RequiresApi
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.ExperimentalComposeUiApi
import androidx.compose.ui.platform.InterceptPlatformTextInput
import androidx.compose.ui.platform.PlatformTextInputInterceptor
import androidx.compose.ui.platform.PlatformTextInputMethodRequest

/**
 * Calls [onType] for everything that is typed in the fields of [content], in dialogs and sheets as well. The keyboard
 * on the screen is another app: touching it is no touch for this one, and somebody who writes a long answer would seem
 * to have gone away.
 */
@OptIn(ExperimentalComposeUiApi::class)
@Composable
fun NoticesTyping(onType: () -> Unit, content: @Composable () -> Unit) {
    val typed by rememberUpdatedState(onType)
    val interceptor = remember {
        PlatformTextInputInterceptor { request, next ->
            next.startInputMethod(
                PlatformTextInputMethodRequest { info -> Listening(request.createInputConnection(info)) { typed() } }
            )
        }
    }
    InterceptPlatformTextInput(interceptor, content)
}

/** Hears every way in which a keyboard changes a text; the longer ones came with Android 13 and 14. */
private class Listening(field: InputConnection, private val onType: () -> Unit) :
    InputConnectionWrapper(field, false) {
    override fun commitText(text: CharSequence?, cursor: Int): Boolean {
        onType()
        return super.commitText(text, cursor)
    }

    @RequiresApi(Build.VERSION_CODES.TIRAMISU)
    override fun commitText(text: CharSequence, cursor: Int, more: TextAttribute?): Boolean {
        onType()
        return super.commitText(text, cursor, more)
    }

    /** Most keyboards write a word this way until it is complete. */
    override fun setComposingText(text: CharSequence?, cursor: Int): Boolean {
        onType()
        return super.setComposingText(text, cursor)
    }

    @RequiresApi(Build.VERSION_CODES.TIRAMISU)
    override fun setComposingText(text: CharSequence, cursor: Int, more: TextAttribute?): Boolean {
        onType()
        return super.setComposingText(text, cursor, more)
    }

    @RequiresApi(Build.VERSION_CODES.UPSIDE_DOWN_CAKE)
    override fun replaceText(start: Int, end: Int, text: CharSequence, cursor: Int, more: TextAttribute?): Boolean {
        onType()
        return super.replaceText(start, end, text, cursor, more)
    }

    override fun deleteSurroundingText(before: Int, after: Int): Boolean {
        onType()
        return super.deleteSurroundingText(before, after)
    }

    override fun sendKeyEvent(event: KeyEvent?): Boolean {
        onType()
        return super.sendKeyEvent(event)
    }
}
