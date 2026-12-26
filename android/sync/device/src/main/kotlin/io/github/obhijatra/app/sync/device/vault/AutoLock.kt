// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.sync.Policy
import kotlinx.coroutines.channels.BufferOverflow
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.filter
import kotlinx.coroutines.flow.merge
import kotlinx.coroutines.flow.onEach
import kotlinx.coroutines.flow.onStart

/**
 * Locks the store after a time without use, also when the app was in the background or the phone asleep
 * meanwhile: timers stand still then, so the time is looked at again when the app comes back. Nothing runs in
 * between but one timer.
 */
class AutoLock(private val vault: Vault) {
    private class Moment(val clock: Long, val elapsed: Long)

    @Volatile
    private var usedAt = now()

    @Volatile
    private var limitMs = Policy().lockAfterSeconds * 1000L
    private val looks = MutableSharedFlow<Unit>(extraBufferCapacity = 1, onBufferOverflow = BufferOverflow.DROP_OLDEST)

    /** Runs until it is cancelled. */
    suspend fun run() {
        usedAt = now()
        val changes = vault.news
            .onEach { if (Topic.LOCK in it) usedAt = now() }
            .filter { Topic.LOCK in it || Topic.SETTINGS in it }
        merge(changes, looks).onStart { emit(Unit) }.collectLatest { watch() }
    }

    /** The person has touched the screen, or is still there in another way, for example while a recording runs. */
    fun used() {
        // The touch that wakes a sleeping phone may come before anybody has looked at the time.
        if (!vault.unlocked.value || idle() < limitMs) usedAt = now() else looks.tryEmit(Unit)
    }

    /** The app is on the screen again. */
    fun cameBack() {
        looks.tryEmit(Unit)
    }

    private suspend fun watch() {
        if (!vault.unlocked.value) return
        try {
            limitMs = vault.policy().lockAfterSeconds * 1000L
        } catch (_: DeviceError) {
            // Locked in the meantime, or the disk failed; then the last known limit counts.
        }
        while (vault.unlocked.value) {
            val left = limitMs - idle()
            if (left <= 0) {
                vault.lock()
                return
            }
            delay(left)
        }
    }

    /** The clock can be set back, and the other time could stand still during sleep; the longer counts. */
    private fun idle(): Long {
        val now = now()
        val then = usedAt
        return maxOf(now.clock - then.clock, now.elapsed - then.elapsed)
    }

    private fun now() = Moment(vault.phone.now(), vault.phone.elapsed())
}
