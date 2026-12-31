// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.lock

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.Session
import io.github.obhijatra.app.sync.device.SyncEngine
import io.github.obhijatra.app.sync.device.phone.Phone
import io.github.obhijatra.app.sync.device.sync.Policy
import io.github.obhijatra.app.sync.device.vault.Topic
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.filter
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.onStart
import kotlinx.coroutines.launch
import kotlinx.coroutines.withTimeoutOrNull

/**
 * Tells the store of whoever is working that they are still there. The store itself locks when they have not been for
 * as long as the administrator allows, also while the app is in the background or the phone sleeps.
 *
 * It notices a long absence only when the app comes back, and then lets an open form save first, which can take a
 * moment. Until then [covers] keeps the screens out of sight: whoever holds the phone now may be somebody else.
 */
class AutoLockWatch(private val session: Session, private val phone: Phone, private val scope: CoroutineScope) {
    private class Moment(val clock: Long, val elapsed: Long)

    @Volatile
    private var usedAt = moment()

    @Volatile
    private var limitMs = Policy().lockAfterSeconds * 1000L
    private val covering = MutableStateFlow(false)

    /** True while nothing may be shown, because the store is about to be locked. */
    val covers: StateFlow<Boolean> = covering.asStateFlow()

    init {
        scope.launch {
            session.now.map { it.working }.distinctUntilChanged().collectLatest { if (it != null) follow(it) }
        }
    }

    /** Whoever has entered a PIN is here. From then on the administrator may change how long they may be away. */
    private suspend fun follow(engine: SyncEngine) {
        usedAt = moment()
        engine.vault.news.filter { Topic.SETTINGS in it }.onStart { emit(emptySet()) }.collect {
            try {
                limitMs = engine.vault.policy().lockAfterSeconds * 1000L
            } catch (_: DeviceError) {
                // Locked in the meantime, or the disk failed; then the last known limit counts.
            }
        }
    }

    /** The screen was touched, a key pressed or something typed. */
    fun used() {
        val engine = session.now.value.working ?: return
        // It may be the touch that wakes the phone, by somebody else.
        if (!coverIfAwayTooLong(engine)) usedAt = moment()
        engine.used()
    }

    /** The app is on the screen again. */
    fun shown() {
        session.now.value.working?.let(::coverIfAwayTooLong)
        session.device.shown()
    }

    private fun coverIfAwayTooLong(engine: SyncEngine): Boolean {
        if (idle() < limitMs) return false
        if (!covering.value) coverUntilLocked(engine)
        return true
    }

    private fun coverUntilLocked(engine: SyncEngine) {
        covering.value = true
        scope.launch {
            // The store may know better, for example because something was recorded all the time.
            withTimeoutOrNull(LONGEST_COVER_MS) { session.now.first { it.working !== engine } }
            usedAt = moment()
            covering.value = false
        }
    }

    /** The clock can be set back, and the other time could stand still during sleep; the longer counts. */
    private fun idle(): Long {
        val now = moment()
        val then = usedAt
        return maxOf(now.clock - then.clock, now.elapsed - then.elapsed)
    }

    private fun moment() = Moment(phone.now(), phone.elapsed())

    private companion object {
        /** A little more than an open form gets to save its last answer. */
        const val LONGEST_COVER_MS = 6000L
    }
}
