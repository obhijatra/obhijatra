// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.api

/**
 * One form being filled. Calls may come from any thread; the engine runs them one at a time.
 * Close the session when done; later calls then throw [IllegalStateException].
 *
 * If the coroutine that made a call is cancelled, the call may still have finished inside the
 * engine (an answer saved, or the position moved) even though the caller sees a cancellation.
 * After a cancelled call, read [current] again before relying on the position.
 */
interface FormSession : AutoCloseable {
    /** Where the session is now. */
    suspend fun current(): Position

    /** Moves to the next item that is relevant now (hidden questions are skipped) and returns it. */
    suspend fun next(): Position

    /** Moves to the previous relevant item and returns it. */
    suspend fun previous(): Position

    /**
     * Answers the current question with the choice whose stored value is [value]. The required
     * and constraint rules of the form apply, as in ODK Collect.
     *
     * @throws IllegalStateException if the current position is not a select-one question.
     */
    suspend fun answerSelectOne(value: String): AnswerOutcome

    override fun close()
}
