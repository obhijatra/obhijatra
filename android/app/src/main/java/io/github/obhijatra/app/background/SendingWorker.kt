// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.background

import android.content.Context
import androidx.work.CoroutineWorker
import androidx.work.WorkerParameters
import io.github.obhijatra.app.ObhijatraApp
import io.github.obhijatra.app.sync.device.BackgroundResult
import kotlinx.coroutines.CancellationException

/** Sends what is waiting on this phone and asks for news. Nobody needs a PIN for that, and nothing is shown. */
internal class SendingWorker(context: Context, parameters: WorkerParameters) : CoroutineWorker(context, parameters) {
    private val app get() = applicationContext as ObhijatraApp

    override suspend fun doWork(): Result {
        // What comes again in a few hours anyway need not be tried again before.
        val isRegular = inputData.getBoolean(IS_REGULAR, false)
        return when (send()) {
            BackgroundResult.DONE -> Result.success()

            BackgroundResult.NEEDS_WIFI -> when {
                // It has lost the Wi-Fi on the way, and will only be started on the next.
                inputData.getBoolean(IS_ON_WIFI, false) -> Result.retry()

                // Until then every other try would only wake the phone.
                else -> Result.success().also { app.background.whenOnWifi() }
            }

            BackgroundResult.LATER -> if (isRegular) Result.success() else Result.retry()
        }
    }

    private suspend fun send(): BackgroundResult = try {
        app.graph().device.sendInBackground()
    } catch (e: CancellationException) {
        // Android needs the phone for something else, and starts this again later. Whatever was sent stays sent.
        throw e
    } catch (_: Exception) {
        // Nobody is here who could be told, and the app shows it when it is opened. WorkManager would write the whole
        // error into the phone's log.
        BackgroundResult.LATER
    }

    internal companion object {
        const val IS_REGULAR = "regular"
        const val IS_ON_WIFI = "wifi"
    }
}
