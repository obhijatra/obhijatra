// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.api

/** An immutable snapshot of one question, safe to hand to the screen on any thread. */
data class QuestionState(
    /** Form path without repeat positions, for example "/data/respondent_backgr/Id10013". */
    val path: String,
    val kind: QuestionKind,
    val required: Boolean,
    val readOnly: Boolean,
    /**
     * Stored values of the choices, in the order the engine presents them: the form's order, or a
     * shuffled order for a randomize() list, which without a seed can change on every call. Empty
     * unless [kind] is a select.
     */
    val choiceValues: List<String>
)

enum class QuestionKind {
    SELECT_ONE,
    SELECT_MULTIPLE,
    INPUT,
    OTHER
}

/** The result of an answer. */
enum class AnswerOutcome {
    ACCEPTED,
    REQUIRED_BUT_EMPTY,
    CONSTRAINT_VIOLATED,

    /** No choice of the current question has that stored value; nothing was saved. */
    NOT_A_CHOICE
}
