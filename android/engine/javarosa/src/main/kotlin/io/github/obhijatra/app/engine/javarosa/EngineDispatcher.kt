// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicLong
import kotlin.coroutines.EmptyCoroutineContext
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/**
 * The one way into JavaRosa (ADR-18 D4). JavaRosa's form model is not thread-safe, and its parser
 * refuses two parses at once, so every call runs on a dispatcher that runs ONE task at a time
 * (`Dispatchers.Default.limitedParallelism(1)`).
 *
 * It does NOT tie the work to one thread: one task may run on one pool thread and the next task on
 * another. That is safe because tasks never overlap and each hand-over between them makes the
 * earlier task's writes visible to the next; code here must never rely on thread-local state.
 * Blocks are plain (non-suspending) functions, so a task cannot pause half-way and let another in.
 */
internal object EngineDispatcher {
    private val dispatcher: CoroutineDispatcher = Dispatchers.Default.limitedParallelism(1)

    /** Counts engine tasks; tests read it to prove tasks never overlap. */
    val probe = ConcurrencyProbe()

    suspend fun <T> run(block: () -> T): T = withContext(dispatcher) { probe.measure(block) }

    /** For tidying up after a call that cannot wait. [block] must not fail. */
    fun later(block: () -> Unit) = dispatcher.dispatch(EmptyCoroutineContext) { probe.measure(block) }
}

/** Counts how many blocks run at the same moment, and the highest number ever seen. */
internal class ConcurrencyProbe {
    private val inside = AtomicInteger(0)
    private val highest = AtomicInteger(0)
    private val total = AtomicLong(0)

    /** Highest number of blocks seen running at the same moment. */
    val peak: Int get() = highest.get()

    /** Number of blocks started so far. */
    val calls: Long get() = total.get()

    fun <T> measure(block: () -> T): T {
        total.incrementAndGet()
        val now = inside.incrementAndGet()
        highest.accumulateAndGet(now) { a, b -> maxOf(a, b) }
        try {
            return block()
        } finally {
            inside.decrementAndGet()
        }
    }
}
