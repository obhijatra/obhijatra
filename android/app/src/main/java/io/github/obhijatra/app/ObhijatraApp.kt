// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import android.app.Application
import android.content.ComponentCallbacks2
import io.github.obhijatra.app.background.BackgroundSending
import io.github.obhijatra.app.core.strings.LanguageChoice
import io.github.obhijatra.app.fill.forgetCache
import io.github.obhijatra.app.sync.device.DeviceError
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext

/** How far the app has come with opening what is stored on this phone. */
sealed interface Opening {
    data object Soon : Opening

    /** @property code of the error, as `errorWords` knows it. */
    data class Failed(val code: String) : Opening

    class Done(val graph: AppGraph) : Opening
}

/** The app as Android starts it: for somebody who opens it, or only to send in the background. */
open class ObhijatraApp : Application() {
    protected val scope = CoroutineScope(SupervisorJob() + Dispatchers.Default)

    val look: Look by lazy { Look(this) }

    /** What happens while the app is not on the screen. */
    val background: BackgroundSending by lazy { BackgroundSending(this, scope) }

    private val making = Mutex()

    @Volatile
    private var made: AppGraph? = null
    private val state = MutableStateFlow<Opening>(Opening.Soon)
    val opening: StateFlow<Opening> = state.asStateFlow()
    private var job: Job? = null

    override fun onCreate() {
        super.onCreate()
        keepWordsOutOfCrashes()
        watchTheMainThread()
        // Read now, so that the first screen waits for it as little as possible.
        scope.launch(Dispatchers.IO) { look }
    }

    /** What lives as long as the app does. Made when it is asked for the first time, off the main thread. */
    suspend fun graph(): AppGraph = making.withLock {
        // Kept inside, so that it is not made twice when whoever asked first does not wait for it.
        made ?: withContext(Dispatchers.IO) { makeGraph().also { made = it } }
    }

    /** Tests put a made-up phone and server here. */
    protected open fun makeGraph(): AppGraph = AppGraph.onThisPhone(this, scope)

    /** Opens what is stored here and starts sending, for somebody who looks at the app. Again after a failure. */
    fun open() {
        if (job?.isActive == true || state.value is Opening.Done) return
        state.value = Opening.Soon
        job = scope.launch { state.value = openNow() }
    }

    private suspend fun openNow(): Opening = try {
        withContext(Dispatchers.IO) {
            forgetCache(cacheDir)
            // Android looks for the folder of this file when it is first asked for; the screens ask on the main thread.
            LanguageChoice.banglaDigits(this@ObhijatraApp)
        }
        val graph = graph()
        coroutineScope {
            // Meanwhile, so that the first form does not wait for it on the main thread.
            launch(Dispatchers.IO) { graph.engine }
            graph.session.start()
        }
        val failure = graph.session.now.value.failure
        if (failure == null) background.watch(graph.device)
        failure?.let { Opening.Failed(it.code.key) } ?: Opening.Done(graph)
    } catch (e: CancellationException) {
        throw e
    } catch (_: Exception) {
        // A fault of this app or of the phone's own services. Whoever is here should learn that, and may try again.
        Opening.Failed(DeviceError.Code.UNEXPECTED.key)
    }

    override fun onTrimMemory(level: Int) {
        super.onTrimMemory(level)
        @Suppress("DEPRECATION")
        when (level) {
            // Others are asked to close first, and nothing is short yet.
            ComponentCallbacks2.TRIM_MEMORY_RUNNING_MODERATE -> {}

            // Nothing is short now either: the app has only left the screen, perhaps for choosing a photo.
            ComponentCallbacks2.TRIM_MEMORY_UI_HIDDEN -> made?.emptyCaches()

            else -> made?.saveMemory()
        }
    }
}
