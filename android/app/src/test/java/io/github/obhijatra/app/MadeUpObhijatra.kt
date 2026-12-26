// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import android.util.Log
import androidx.work.Configuration
import androidx.work.testing.SynchronousExecutor
import androidx.work.testing.WorkManagerTestInitHelper
import io.github.obhijatra.app.sync.device.session.MadeUpApp
import java.nio.file.Files
import kotlin.time.Duration.Companion.seconds
import kotlin.time.TimeSource
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.async
import kotlinx.coroutines.test.TestCoroutineScheduler

/**
 * The real app on a made-up phone, with a made-up server. For tests that name it as their application. Below the
 * screens time passes only when a test says so.
 */
@OptIn(ExperimentalCoroutinesApi::class)
class MadeUpObhijatra : ObhijatraApp() {
    val scheduler = TestCoroutineScheduler()
    val below = MadeUpApp(Files.createTempDirectory("phone").toFile(), scheduler)

    /** Thrown when the app makes what lives as long as it does. */
    @Volatile
    var fault: Exception? = null

    /** How often that was made. */
    @Volatile
    var made = 0

    override fun onCreate() {
        val configuration =
            Configuration.Builder().setMinimumLoggingLevel(Log.ASSERT).setExecutor(SynchronousExecutor()).build()
        WorkManagerTestInitHelper.initializeTestWorkManager(this, configuration)
        super.onCreate()
    }

    override fun makeGraph(): AppGraph {
        fault?.let { throw it }
        made++
        return AppGraph(below.phone, below.session, below.scope)
    }

    /** Lets things happen, on all threads, until this is so. The time of the made-up phone passes a little with it. */
    fun until(what: String, isSo: () -> Boolean) {
        val start = TimeSource.Monotonic.markNow()
        while (!isSo()) {
            check(start.elapsedNow() < 30.seconds) { "waited too long until $what" }
            scheduler.advanceTimeBy(10)
            Thread.sleep(1)
        }
    }

    /** Does something below the screens to its end. */
    fun <T> run(what: suspend () -> T): T {
        val done = CoroutineScope(Dispatchers.Default).async { what() }
        until("it has come to its end") { done.isCompleted }
        return done.getCompleted()
    }

    override fun onTerminate() {
        super.onTerminate()
        below.phone.folder.deleteRecursively()
    }
}
