// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.places

import kotlin.coroutines.CoroutineContext
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel

/**
 * What lives for as long as somebody stays somewhere: until they leave the place, or until the app is locked. Turning
 * the phone does not end it. Only for the main thread.
 */
class Stay internal constructor(context: CoroutineContext) {
    /** Ends with the stay. What must not stop halfway belongs into the scope of the app instead. */
    val scope = CoroutineScope(context + SupervisorJob(context[Job]))
    private val kept = HashMap<Class<*>, Any>()

    /** The one of this class that belongs to this stay, made when it is asked for the first time. */
    inline fun <reified T : Any> keep(noinline make: (CoroutineScope) -> T): T = keep(T::class.java, make)

    @PublishedApi
    internal fun <T : Any> keep(type: Class<T>, make: (CoroutineScope) -> T): T =
        checkNotNull(type.cast(kept.getOrPut(type) { make(scope) }))

    /** What was kept can still be read, because a screen may go on fading for a moment. It does nothing any more. */
    internal fun end() = scope.cancel()
}

/**
 * A place that somebody has come to and not left yet.
 *
 * @property key is its own: no other visit ever gets it, also not after the app has started anew. It stays the same
 * while the app is locked and when Android has ended it, so whatever has to be found again then is kept under it.
 */
class Entry internal constructor(val key: String, val place: Place, val stay: Stay) {
    /** The holder of this place's screen, made when it is asked for the first time. */
    inline fun <reified T : Any> keep(noinline make: (CoroutineScope) -> T): T = stay.keep(make)
}
