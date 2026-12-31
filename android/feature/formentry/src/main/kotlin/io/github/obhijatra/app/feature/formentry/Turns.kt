// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/** Does one thing after another, in the order in which it was asked for, and says what did not work. */
@Stable
internal class Turns(private val scope: CoroutineScope, private val readTyped: suspend () -> Unit) {
    private val order = Mutex()

    /** Those that have been asked for and are not done. */
    private var pending by mutableIntStateOf(0)
    val isBusy: Boolean get() = pending > 0

    /** One press never does two things, however fast a finger is. */
    var isMoving by mutableStateOf(false)
        private set
    var trouble by mutableStateOf<Trouble?>(null)

    /** Work for the engine that does not lead elsewhere. */
    fun turn(work: suspend () -> Unit) {
        pending++
        scope.launch {
            try {
                inTurn(work)
            } finally {
                pending--
            }
        }
    }

    /** Going elsewhere. What was typed is read first. False when the person is on the way already. */
    fun move(work: suspend () -> Unit): Boolean {
        if (isMoving) return false
        isMoving = true
        turn {
            try {
                readTyped()
                work()
            } finally {
                isMoving = false
            }
        }
        return true
    }

    suspend fun inTurn(work: suspend () -> Unit) = order.withLock {
        try {
            trouble = null
            work()
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) { // From the engine or the app around the form; neither may end the app.
            trouble = Trouble.of(e)
        }
    }
}
