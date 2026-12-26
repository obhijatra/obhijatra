// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.foundation.text.input.setTextAndPlaceCursorAtEnd
import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.NodeId

/**
 * The text boxes of one question: one of them, or two that make up one answer. Nothing is read while someone
 * types, because Bangla keyboards build a letter from several keys. What is typed stays exactly as typed, also
 * when it is no answer: ৩৩ is not rewritten to 33.
 *
 * It belongs to the form and not to the screen, so that turning the phone loses nothing.
 */
internal class TypedField(
    val question: NodeId,
    answer: Answer?,
    shown: List<String>,
    /** Depends on the language of the app, which can change while the text stays. */
    var read: (List<String>) -> Reading
) {
    val boxes = shown.map { TextFieldState(it) }

    /** The texts that have been read, or that show [stands]. */
    private var known = shown

    /** The answer that [known] stands for. */
    private var stands = answer

    val texts: List<String> get() = boxes.map { it.text.toString() }

    /** Something was typed that has not been read yet. */
    val isDirty: Boolean get() = texts != known

    /** These texts have been read as [answer]; null when they are no answer. */
    fun settle(texts: List<String>, answer: Answer?) {
        known = texts
        stands = answer
    }

    /** Shows an answer that did not come from these boxes. What someone is typing is left alone. */
    fun show(answer: Answer?, texts: List<String>) {
        if (isDirty || answer == stands) return
        put(texts)
        settle(texts, answer)
    }

    /** Writes into the boxes as if it were typed. */
    fun put(texts: List<String>) = boxes.zip(texts).forEach { (box, text) ->
        if (box.text.toString() != text) box.setTextAndPlaceCursorAtEnd(text)
    }

    /** Shows the same answer in tidier writing, such as with commas. */
    fun rewrite(texts: List<String>) {
        if (isDirty) return
        put(texts)
        settle(texts, stands)
    }

    fun clear() {
        put(boxes.map { "" })
        settle(texts, null)
    }
}
