// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.foundation.focusable
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusProperties
import androidx.compose.ui.focus.focusRequester
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.engine.api.NodeId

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

    /** False when what is meant is not on the screen. */
    suspend fun send(to: FocusRequester): Boolean {
        aim = to
        repeat(FRAMES) {
            withFrameNanos { }
            try {
                if (to.requestFocus()) return true
            } catch (_: IllegalStateException) {
                // A page that has just arrived may not be drawn yet.
            }
        }
        return false
    }

    private companion object {
        const val FRAMES = 5
    }
}

/** Words that can be given the focus, so that a screen reader goes on from there. */
@Composable
internal fun Modifier.readable(focuses: Focuses, by: FocusRequester): Modifier =
    focusRequester(by).focusProperties { canFocus = focuses.aim === by }.focusable()
