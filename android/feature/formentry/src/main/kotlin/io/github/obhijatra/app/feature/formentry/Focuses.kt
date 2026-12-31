// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.focusable
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusProperties
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.input.InputMode
import androidx.compose.ui.platform.LocalInputModeManager
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.engine.api.NodeId
import kotlinx.coroutines.launch

/** Where the focus can be sent on one page: to the words of a question, to what answers it, or to a heading. */
internal class Focuses {
    val top = FocusRequester()
    val problems = FocusRequester()
    private val words = HashMap<NodeId, FocusRequester>()
    private val answers = HashMap<NodeId, FocusRequester>()

    /**
     * The words that are to be read out next. Only they take the focus: otherwise the keyboard's "next" would stop
     * at every text between two fields.
     */
    var aim by mutableStateOf<FocusRequester?>(null)
        private set

    fun words(question: NodeId): FocusRequester = words.getOrPut(question) { FocusRequester() }

    fun answer(question: NodeId): FocusRequester = answers.getOrPut(question) { FocusRequester() }

    /** The focus is on its way to somewhere. */
    val isSending: Boolean get() = sent > 0
    private var sent = 0

    /** False when what is meant is not on the screen. */
    suspend fun send(to: FocusRequester): Boolean {
        aim = to
        sent++
        try {
            repeat(FRAMES) {
                withFrameNanos { }
                try {
                    if (to.requestFocus()) return true
                } catch (_: IllegalStateException) {
                    // A page that has just arrived may not be drawn yet.
                }
            }
            return false
        } finally {
            sent--
        }
    }

    private companion object {
        const val FRAMES = 5
    }
}

/** Words that can be given the focus, so that a screen reader goes on from there. */
@Composable
internal fun Modifier.readable(focuses: Focuses, by: FocusRequester): Modifier =
    focusRequester(by).focusProperties { canFocus = focuses.aim === by }.focusable()

/**
 * Keeps the focus at a question when what has it goes away or cannot be pressed any more, such as the arrow that has
 * moved a choice to the last place. Android would send it to the top of the screen, where the next press of the same
 * key closes the form.
 */
@Composable
internal fun Modifier.keepsFocus(focuses: Focuses, words: FocusRequester): Modifier {
    val mode = LocalInputModeManager.current
    val scope = rememberCoroutineScope()
    val stay = remember { Stay() }
    return onFocusChanged {
        val isLost = stay.hadFocus && !it.hasFocus && !stay.isLeft
        stay.hadFocus = it.hasFocus
        stay.isLeft = false
        // Whoever touches the screen has no focus on a button to lose.
        if (isLost && !focuses.isSending && mode.inputMode == InputMode.Keyboard) scope.launch { focuses.send(words) }
    }.focusProperties { onExit = { stay.isLeft = true } }.focusGroup()
}

/** Whether the focus is within something, and whether it was led out of it. */
private class Stay {
    var hadFocus = false
    var isLeft = false
}
