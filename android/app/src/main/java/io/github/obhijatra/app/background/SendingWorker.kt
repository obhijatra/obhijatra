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
    override suspend fun doWork(): Result = if (send() || inputData.getBoolean(IS_REGULAR, false)) {
        // What comes again in a few hours anyway need not be tried again before.
        Result.success()
    } else {
        Result.retry()
    }

    /** False if something is left that may go later. */
    private suspend fun send(): Boolean = try {
        (applicationContext as ObhijatraApp).graph().device.sendInBackground() == BackgroundResult.DONE
    } catch (e: CancellationException) {
        // Android needs the phone for something else, and starts this again later. Whatever was sent stays sent.
        throw e
    } catch (_: Exception) {
        // Nobody is here who could be told, and the app shows it when it is opened. WorkManager would write the whole
        // error into the phone's log.
        false
    }

    internal companion object {
        const val IS_REGULAR = "regular"
    }
}
