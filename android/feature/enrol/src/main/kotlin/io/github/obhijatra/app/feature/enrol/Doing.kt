// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import io.github.obhijatra.app.sync.device.DeviceError
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.async
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.launch

// How the holders of this module do what a person asks for, and read what the store has.

/**
 * What went wrong in [work], or null. A fault of ours, for which there is no code, is UNEXPECTED: it does not end the
 * app, and it does not stay hidden either.
 */
internal suspend fun problemOf(work: suspend () -> Unit): DeviceError? = try {
    work()
    null
} catch (e: CancellationException) {
    throw e
} catch (e: DeviceError) {
    e
} catch (e: Exception) {
    DeviceError(DeviceError.Code.UNEXPECTED, cause = e)
} catch (e: OutOfMemoryError) {
    // Checking a PIN takes a lot of memory on purpose, and a small phone may not have it at this moment.
    DeviceError(DeviceError.Code.UNEXPECTED, cause = e)
}

/** The code to show. When the store was locked in the middle there is none: the lock screen says it. */
internal val DeviceError?.toShow: String?
    get() = this?.code?.takeIf { it != DeviceError.Code.LOCKED }?.key

/**
 * Does [work] in the scope of the app, so that it goes on to its end when the person leaves the screen meanwhile. For
 * what must not stay half done. Gives back what went wrong.
 */
internal suspend fun CoroutineScope.toItsEnd(work: suspend () -> Unit): DeviceError? = async { problemOf(work) }.await()

/** While much changes, the store is read again only this often. */
private const val BETWEEN_READS_MS = 250L

/** Calls [read] at once, and again after a change in [news]. Several changes that come together count as one. */
internal suspend fun readAgainAfter(news: Flow<*>, read: suspend () -> Unit): Unit = coroutineScope {
    val stale = Channel<Unit>(Channel.CONFLATED)
    // Undispatched, so that nothing which changes from now on is missed.
    launch(start = CoroutineStart.UNDISPATCHED) { news.collect { stale.trySend(Unit) } }
    read()
    for (change in stale) {
        read()
        delay(BETWEEN_READS_MS)
    }
}
