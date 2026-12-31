// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.mutableStateMapOf
import io.github.obhijatra.app.engine.api.Choice
import io.github.obhijatra.app.engine.api.NodeId
import io.github.obhijatra.app.engine.api.QuestionNode

/** What is typed into the searches of the long lists on a page, and what they find. */
@Stable
internal class Searches {
    private val queries = HashMap<NodeId, TextFieldState>()
    private val found = mutableStateMapOf<NodeId, List<Choice>>()

    /** On another page every search begins anew. */
    fun forget() {
        queries.clear()
        found.clear()
    }

    fun query(question: NodeId): TextFieldState = queries.getOrPut(question) { TextFieldState() }

    /** How many choices a search has found; null when nothing is searched for. */
    fun hits(question: QuestionNode): Int? = found[question.id]?.size

    fun listed(question: QuestionNode): List<Choice> = found[question.id] ?: question.choices

    @Composable
    fun Watch(question: QuestionNode) {
        val now = rememberFound(question.choices, query(question.id))
        SideEffect { if (now == question.choices) found.remove(question.id) else found[question.id] = now }
    }
}
