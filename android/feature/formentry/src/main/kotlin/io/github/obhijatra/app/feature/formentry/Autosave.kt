// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/** Saves shortly after each change, one save at a time, and knows whether the last one worked. */
internal class Autosave(private val scope: CoroutineScope, private val write: suspend () -> Unit) {
    private val writing = Mutex()
    private var changes = 0
    private var written = 0
    private var waiting: Job? = null
    private var isStopped = false

    /** When the last save was done, in milliseconds. */
    var savedAt by mutableStateOf<Long?>(null)
        private set
    var failure by mutableStateOf<Exception?>(null)
        private set

    /** Something has changed. */
    fun soon() {
        changes++
        if (waiting?.isActive == true) return
        waiting = scope.launch {
            delay(WAIT)
            waiting = null
            now()
        }
    }

    /** True once everything up to now has been saved. */
    suspend fun now(): Boolean = writing.withLock {
        val upTo = changes
        if (isStopped || written == upTo) return@withLock true
        try {
            write()
            written = upTo
            savedAt = System.currentTimeMillis()
            failure = null
            true
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) { // The app around the form decides what can go wrong.
            failure = e
            false
        }
    }

    /** Runs [work] that writes the draft itself, so that no older one can arrive after it. */
    suspend fun <T> apart(work: suspend () -> T): T = writing.withLock {
        check(!isStopped) { "This record is being thrown away." }
        work()
    }

    /** Nothing is written any more once this returns. */
    suspend fun stop() = writing.withLock { isStopped = true }

    fun goOn() {
        isStopped = false
    }

    private companion object {
        /** Long enough to put several changes into one save, short enough that a crash costs nothing. */
        const val WAIT = 300L
    }
}
