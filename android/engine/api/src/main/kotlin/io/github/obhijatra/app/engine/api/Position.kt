// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.api

/**
 * A place in a form. [path] values are form paths without repeat positions, for example
 * "/data/household/member".
 */
sealed interface Position {
    data object BeginningOfForm : Position

    data object EndOfForm : Position

    data class Group(val path: String) : Position

    data class RepeatInstance(val path: String) : Position

    /** The point where the person filling the form may add another repeat. */
    data class RepeatPrompt(val path: String) : Position

    data class Question(val state: QuestionState) : Position
}
