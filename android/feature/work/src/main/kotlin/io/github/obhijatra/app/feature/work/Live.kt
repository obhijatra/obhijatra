// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.deviceCode
import io.github.obhijatra.app.sync.device.isCode
import io.github.obhijatra.app.sync.device.vault.Topic
import io.github.obhijatra.app.sync.device.vault.Vault
import kotlin.time.TimeSource
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull

/** Changes often come in bundles, such as one for every photo of a record. */
private const val SETTLE_MS = 80L

/** A long list is not read again before this many times as long as reading it took: the phone has more to do. */
private const val REST = 3

/**
 * Something that is read from the store, and read again when one of its topics has news, but only while somebody
 * looks at it. It is never read twice at the same time. What was read before stays when reading it again fails.
 */
internal class Live<T>(
    vault: Vault,
    scope: CoroutineScope,
    private val work: CoroutineDispatcher,
    private vararg val topics: Topic,
    private val read: suspend () -> T
) {
    private val here = MutableStateFlow<Loaded<T>>(Loaded.Soon)
    val shown: StateFlow<Loaded<T>> = here.asStateFlow()

    /** Counts the reasons to read it, and which of them the last reading has dealt with. */
    private val reasons = MutableStateFlow(1L)
    private var done = 0L
    private val hurry = Channel<Unit>(Channel.CONFLATED)

    init {
        scope.whileOpen(vault, { here.value = Loaded.Soon }) {
            launch(start = CoroutineStart.UNDISPATCHED) {
                vault.news.collect { news -> if (news.any { it in topics }) reasons.update { it + 1 } }
            }
            here.whileLookedAt { keepFresh() }
        }
    }

    /** Reads it again at once: the person asks for it, or something is wanted that no news tells of. */
    fun again() {
        reasons.update { it + 1 }
        hurry.trySend(Unit)
    }

    private suspend fun keepFresh() {
        // Whoever begins to look is not kept waiting, and gets another try at what could not be read.
        if ((here.value as? Loaded.Here)?.stale != null || here.value is Loaded.Failed) again()
        var pause = if (reasons.value == done) SETTLE_MS else 0
        while (true) {
            reasons.first { it != done }
            if (pause > 0) withTimeoutOrNull(pause) { hurry.receive() }
            val reason = reasons.value
            val began = TimeSource.Monotonic.markNow()
            here.value = tryToRead()
            done = reason
            pause = maxOf(SETTLE_MS, REST * began.elapsedNow().inWholeMilliseconds)
        }
    }

    private suspend fun tryToRead(): Loaded<T> = try {
        Loaded.Here(withContext(work) { read() })
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        val before = here.value
        when {
            // Everything here ends at this moment.
            e.isCode(DeviceError.Code.LOCKED) -> Loaded.Soon

            before is Loaded.Here && !e.isCode(DeviceError.Code.NOT_FOUND) -> before.copy(stale = e.deviceCode.key)

            else -> Loaded.Failed(e.deviceCode.key)
        }
    }
}

/**
 * Does [work] as long as the store is open and this scope lives. Once the store is locked nothing of it may be left on
 * a screen or in memory: that is what [clear] is for.
 */
internal fun CoroutineScope.whileOpen(vault: Vault, clear: () -> Unit, work: suspend CoroutineScope.() -> Unit) {
    // Undispatched, so that no news is missed and [clear] is called even if the scope ends at once.
    launch(start = CoroutineStart.UNDISPATCHED) {
        try {
            coroutineScope {
                val all = launch(start = CoroutineStart.UNDISPATCHED) { work() }
                vault.unlocked.first { !it }
                all.cancel()
            }
        } finally {
            // An app that ends this scope as soon as the store is locked may be quicker than the line above.
            if (!vault.unlocked.value) clear()
        }
    }
}

/** Does [work] whenever somebody collects this, and stops it when nobody does. */
internal suspend fun MutableStateFlow<*>.whileLookedAt(work: suspend () -> Unit) =
    subscriptionCount.map { it > 0 }.distinctUntilChanged().collectLatest { if (it) work() }
