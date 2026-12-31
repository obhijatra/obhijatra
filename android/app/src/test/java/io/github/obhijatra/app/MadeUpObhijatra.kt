// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import android.os.Looper
import android.util.Log
import androidx.work.Configuration
import androidx.work.testing.SynchronousExecutor
import androidx.work.testing.WorkManagerTestInitHelper
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.feature.formentry.Phone
import io.github.obhijatra.app.fill.Photo
import io.github.obhijatra.app.sync.device.session.MadeUpApp
import java.nio.file.Files
import java.util.concurrent.ExecutionException
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import kotlin.coroutines.CoroutineContext
import kotlin.time.Duration
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.seconds
import kotlin.time.TimeSource
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.async
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.test.TestCoroutineScheduler
import org.robolectric.shadows.ShadowLooper
import org.robolectric.util.ReflectionHelpers

/**
 * The real app on a made-up phone, with a made-up server. For tests that name it as their application. Below the
 * screens time passes only when a test says so.
 *
 * What happens there never happens on the main thread, on which the screens are drawn. The store does not answer it: an
 * app that waits for its disk there would stand still on a cheap phone.
 */
@OptIn(ExperimentalCoroutinesApi::class)
class MadeUpObhijatra : ObhijatraApp() {
    private val scheduler = TestCoroutineScheduler()
    private val elsewhere = Executors.newSingleThreadExecutor()

    /** On the phone the databases never work on the thread that asks them. Here only the main thread is spared. */
    private val disk = object : CoroutineDispatcher() {
        override fun isDispatchNeeded(context: CoroutineContext) = isMain()

        override fun dispatch(context: CoroutineContext, block: Runnable) = elsewhere.execute(block)
    }
    val below = MadeUpApp(Files.createTempDirectory("phone").toFile(), scheduler, disk)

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
        // The screens ask the computer for the time, so the made-up phone must not live in another month.
        below.phone.setClock(System.currentTimeMillis() - below.phone.now())
        below.phone.databases.fault = ::refuseTheMainThread
        super.onCreate()
    }

    /** Kept as well, because the app shows a fault to people and goes on. */
    @Volatile
    var waited: Exception? = null

    private fun refuseTheMainThread(@Suppress("UNUSED_PARAMETER") sql: String) {
        if (!isMain()) return
        throw IllegalStateException("The main thread waits for the store.").also { waited = it }
    }

    private fun isMain() = Looper.myLooper() == Looper.getMainLooper()

    override fun makeGraph(): AppGraph {
        fault?.let { throw it }
        made++
        val senses = Phone(camera = { _, _, onPhoto -> DsButton("Click", { onPhoto(Photo(0)) }) })
        return AppGraph(below.phone, below.session, below.scope, senses)
    }

    /** Lets this much time go by below the screens, and everything happen that is due by then. */
    fun later(time: Duration = Duration.ZERO) = try {
        elsewhere.submit {
            scheduler.advanceTimeBy(time)
            scheduler.runCurrent()
        }.get().let {}
    } catch (e: ExecutionException) {
        throw e.cause ?: e
    }

    /**
     * Lets things happen, on all threads, until this is so. The time of the made-up phone passes a little with it.
     *
     * @param inRealTime it passes as fast as it does here. Otherwise it is several times as fast: the few seconds
     *   that a form gets to save before the lock are over then while the threads that save it have hardly begun.
     */
    fun until(what: String, inRealTime: Boolean = false, isSo: () -> Boolean) {
        val start = TimeSource.Monotonic.markNow()
        var passed = Duration.ZERO
        while (!isSo()) {
            val now = start.elapsedNow()
            check(now < 30.seconds) { "waited too long until $what" }
            if (isMain()) ShadowLooper.idleMainLooper(10, TimeUnit.MILLISECONDS)
            val step = if (inRealTime) (now - passed).inWholeMilliseconds.milliseconds else 10.milliseconds
            later(step)
            passed += step
            Thread.sleep(1)
        }
    }

    /** Does something below the screens to its end. See [until] for the time that passes meanwhile. */
    fun <T> run(inRealTime: Boolean = false, what: suspend () -> T): T {
        val done = CoroutineScope(Dispatchers.Default).async { what() }
        until("it has come to its end", inRealTime) { done.isCompleted }
        return done.getCompleted()
    }

    /**
     * Android has ended the app: it starts anew on the same files, with nothing left in its memory. Robolectric has one
     * application for each test, so this one has to forget.
     */
    fun endAndStartAgain() {
        run { below.openAgain() }
        below.phone.databases.fault = ::refuseTheMainThread
        ReflectionHelpers.setField(ObhijatraApp::class.java, this, "made", null)
        ReflectionHelpers.getField<MutableStateFlow<Opening>>(this, "state").value = Opening.Soon
    }

    override fun onTerminate() {
        super.onTerminate()
        elsewhere.shutdownNow()
        below.phone.folder.deleteRecursively()
    }
}
