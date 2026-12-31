// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.deviceCode
import io.github.obhijatra.app.sync.device.isCode
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/**
 * Work that a press of a button sets off. It goes on to its end in [lasting] when the person leaves the screen, and
 * while it runs another press of the same button does nothing. All of this is called on the main thread.
 */
internal class Errands(private val lasting: CoroutineScope) {
    private val now = MutableStateFlow(emptySet<Any>())

    /** What is going on, by the names given to [run]. */
    val running: StateFlow<Set<Any>> = now.asStateFlow()

    /** [onFailure] does not hear of a store that was locked meanwhile: the lock screen says enough. */
    fun run(name: Any, onFailure: (Exception) -> Unit = {}, work: suspend () -> Unit) {
        if (name in now.value) return
        now.update { it + name }
        lasting.launch {
            try {
                work()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                if (!e.isCode(DeviceError.Code.LOCKED)) onFailure(e)
            } finally {
                now.update { it - name }
            }
        }
    }
}

/** The code of any error, as `errorWords` knows it. */
internal val Exception.code: String get() = deviceCode.key
