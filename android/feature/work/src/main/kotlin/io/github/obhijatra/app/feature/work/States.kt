// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import io.github.obhijatra.app.sync.device.vault.Topic
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.flowOn
import kotlinx.coroutines.withContext

// What the holders make their states of. All of it works only while somebody looks, and forgets everything when the
// store is locked.

/** Something that is read from the store of whoever is working; see [Live]. */
internal fun <T> Desk.live(scope: CoroutineScope, vararg topics: Topic, read: suspend () -> T): Live<T> =
    Live(vault, scope, host.work, *topics, read = read)

/**
 * Something that no news tells of, such as the room that is left on the phone. It is looked up whenever somebody
 * begins to look, for example because they come back from Android's settings. It only adds to a screen, so [unknown]
 * stands for it as long as it is not known.
 */
internal fun <T> Desk.glance(scope: CoroutineScope, unknown: T, look: suspend () -> T): StateFlow<T> {
    val last = MutableStateFlow(unknown)
    scope.whileOpen(vault, { last.value = unknown }) {
        last.whileLookedAt {
            try {
                last.value = withContext(host.work) { look() }
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                // What was known before is still the best there is.
            }
        }
    }
    return last.asStateFlow()
}

/**
 * A state that is put together from others, away from the main thread. Only its [first] value is made here, from what
 * is known already, so that a screen does not begin empty each time. [nothing] is left of it when the store is locked.
 */
internal fun <T> Desk.state(scope: CoroutineScope, nothing: T, first: T, from: Flow<T>): StateFlow<T> {
    val state = MutableStateFlow(first)
    scope.whileOpen(vault, { state.value = nothing }) {
        // Compared over there as well, because long lists take their time.
        state.whileLookedAt { from.distinctUntilChanged().flowOn(host.work).collect { state.value = it } }
    }
    return state.asStateFlow()
}

internal fun <A, B, T> Desk.state(
    scope: CoroutineScope,
    nothing: T,
    a: StateFlow<A>,
    b: StateFlow<B>,
    shown: (A, B) -> T
): StateFlow<T> = state(scope, nothing, shown(a.value, b.value), combine(a, b, shown))

internal fun <A, B, C, T> Desk.state(
    scope: CoroutineScope,
    nothing: T,
    a: StateFlow<A>,
    b: StateFlow<B>,
    c: StateFlow<C>,
    shown: (A, B, C) -> T
): StateFlow<T> = state(scope, nothing, shown(a.value, b.value, c.value), combine(a, b, c, shown))

internal fun <A, B, C, D, T> Desk.state(
    scope: CoroutineScope,
    nothing: T,
    a: StateFlow<A>,
    b: StateFlow<B>,
    c: StateFlow<C>,
    d: StateFlow<D>,
    shown: (A, B, C, D) -> T
): StateFlow<T> = state(scope, nothing, shown(a.value, b.value, c.value, d.value), combine(a, b, c, d, shown))

internal fun <A, B, C, D, E, T> Desk.state(
    scope: CoroutineScope,
    nothing: T,
    a: StateFlow<A>,
    b: StateFlow<B>,
    c: StateFlow<C>,
    d: StateFlow<D>,
    e: StateFlow<E>,
    shown: (A, B, C, D, E) -> T
): StateFlow<T> =
    state(scope, nothing, shown(a.value, b.value, c.value, d.value, e.value), combine(a, b, c, d, e, shown))
