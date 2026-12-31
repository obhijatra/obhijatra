// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.network

import java.io.IOException
import java.util.concurrent.Executor
import kotlin.coroutines.resumeWithException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.asExecutor
import kotlinx.coroutines.suspendCancellableCoroutine
import okhttp3.Call

/** Threads that may wait for the network. */
internal val waitingThreads: Executor = Dispatchers.IO.asExecutor()

/**
 * Does [work] for this call on a thread that may wait. Cancelling the coroutine cuts the connection and
 * returns at once, even if the thread is still busy, for example with looking up the server's address. What
 * [work] gives when nobody waits for it any more goes to [late].
 */
internal suspend fun <T> Call.blocking(late: (T) -> Unit = {}, work: () -> T): T =
    suspendCancellableCoroutine { waiting ->
        waiting.invokeOnCancellation { cancel() }
        waitingThreads.execute {
            try {
                val result = work()
                waiting.resume(result) { _, value, _ -> late(value) }
            } catch (e: RuntimeException) {
                // Whatever goes wrong in OkHttp or the system's TLS means that there is no answer.
                waiting.resumeWithException(IOException("The request failed", e))
            } catch (e: Throwable) {
                waiting.resumeWithException(e)
            }
        }
    }
