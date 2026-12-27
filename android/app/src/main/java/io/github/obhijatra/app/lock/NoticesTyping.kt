// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.lock

import android.os.Build
import android.view.KeyEvent
import android.view.inputmethod.EditorInfo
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
 * Stands between the fields of [content], in dialogs and sheets as well, and the keyboard on the screen, which is
 * another app.
 *
 * [onType] is called for everything that is typed. Touching the keyboard is no touch for this app, and somebody who
 * writes a long answer would seem to have gone away.
 *
 * The keyboard is asked to learn nothing. Names and illnesses would otherwise stay in its dictionary, outside the
 * encrypted store, and come up as suggestions in other apps. It is only a request: a keyboard may ignore it.
 */
@OptIn(ExperimentalComposeUiApi::class)
@Composable
fun NoticesTyping(onType: () -> Unit, content: @Composable () -> Unit) {
    val typed by rememberUpdatedState(onType)
    val interceptor = remember {
        PlatformTextInputInterceptor { request, next ->
            next.startInputMethod(
                PlatformTextInputMethodRequest { info ->
                    // The field fills in its own wishes first, and would take this one out again.
                    val field = request.createInputConnection(info)
                    info.imeOptions = info.imeOptions or EditorInfo.IME_FLAG_NO_PERSONALIZED_LEARNING
                    Listening(field) { typed() }
                }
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
