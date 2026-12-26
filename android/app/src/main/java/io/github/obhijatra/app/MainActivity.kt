// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import android.content.Context
import android.content.Intent
import android.graphics.Color
import android.os.Build
import android.os.Bundle
import android.os.SystemClock
import android.view.View
import android.view.ViewTreeObserver
import android.view.WindowManager
import androidx.activity.ComponentActivity
import androidx.activity.SystemBarStyle
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.viewModels
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.toArgb
import androidx.core.graphics.drawable.toDrawable
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.lifecycleScope
import androidx.lifecycle.repeatOnLifecycle
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsSnackbars
import io.github.obhijatra.app.core.designsystem.DsTheme
import io.github.obhijatra.app.core.strings.inAppLanguage
import io.github.obhijatra.app.feature.formentry.LocalPhone
import io.github.obhijatra.app.feature.work.Desk
import io.github.obhijatra.app.feature.work.LooksPanel
import io.github.obhijatra.app.feature.work.WorkHolder
import io.github.obhijatra.app.feature.work.WorkPlace
import io.github.obhijatra.app.feature.work.WorkScreen
import io.github.obhijatra.app.feature.work.hold
import io.github.obhijatra.app.fill.AnswersHolder
import io.github.obhijatra.app.fill.AnswersScreen
import io.github.obhijatra.app.fill.FillHolder
import io.github.obhijatra.app.fill.FillScreen
import io.github.obhijatra.app.fill.Task
import io.github.obhijatra.app.lock.NoticesTyping
import io.github.obhijatra.app.lock.NoticesUse
import io.github.obhijatra.app.places.Entry
import io.github.obhijatra.app.places.Place
import io.github.obhijatra.app.places.PlacesOnScreen
import kotlinx.coroutines.launch

/** The only window of the app. What it shows is in [MainModel]; where the screens are put into it is [Shown]. */
class MainActivity : ComponentActivity() {
    private val app get() = application as ObhijatraApp
    private val model: MainModel by viewModels { MainModel.Factory }
    private val graph get() = (app.opening.value as? Opening.Done)?.graph
    private val notices = NoticesUse { graph?.autoLock?.used() }

    override fun attachBaseContext(base: Context) =
        super.attachBaseContext(readBeforeTheFirstPicture { base.inAppLanguage() })

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        hideFromOtherApps()
        app.open()
        model.windowIsNew()
        notices.follow(window)
        lifecycleScope.launch {
            repeatOnLifecycle(Lifecycle.State.STARTED) { for (what in model.forWindow) what(this@MainActivity) }
        }
        // An activity that is made again has taken up its intent already.
        if (savedInstanceState == null) takeUp(intent)
        val looks = readBeforeTheFirstPicture { app.look }.now
        setContent {
            val look by looks.collectAsState()
            DsTheme(look) {
                PhoneBars()
                NoticesTyping({ graph?.autoLock?.used() }) { Content() }
            }
        }
        window.decorView.waitForContent()
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        takeUp(intent)
    }

    private fun takeUp(intent: Intent) {
        intent.sharedText()?.let(model::offer)
    }

    override fun onStart() {
        super.onStart()
        graph?.autoLock?.shown()
    }

    override fun onStop() {
        super.onStop()
        if (!isChangingConfigurations) app.background.appLeft()
    }

    /** Every touch and every key of a keyboard that is a device. What is typed on the screen comes another way. */
    override fun onUserInteraction() {
        super.onUserInteraction()
        graph?.autoLock?.used()
    }

    override fun onWindowFocusChanged(hasFocus: Boolean) {
        super.onWindowFocusChanged(hasFocus)
        if (!hasFocus) notices.lookForDialogs()
    }

    /** No answers in pictures of the screen, in recordings of it or in the list of recent apps. */
    private fun hideFromOtherApps() {
        if (!BuildConfig.DEBUG) {
            window.addFlags(WindowManager.LayoutParams.FLAG_SECURE)
        } else if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            setRecentsScreenshotEnabled(false)
        }
    }

    /** Leaves the picture with which Android starts the app on the screen until there is something else to show. */
    private fun View.waitForContent() {
        val latest = SystemClock.uptimeMillis() + LONGEST_START_MS
        viewTreeObserver.addOnPreDrawListener(object : ViewTreeObserver.OnPreDrawListener {
            override fun onPreDraw(): Boolean {
                val isReady = model.opening.value != Opening.Soon || SystemClock.uptimeMillis() >= latest
                if (isReady) viewTreeObserver.removeOnPreDrawListener(this)
                return isReady
            }
        })
    }

    /** What Android draws itself follows the look of the app, which need not be the one of the phone. */
    @Composable
    private fun PhoneBars() {
        val colours = Ds.colours
        // Not later than the first picture, which would jump otherwise.
        DisposableEffect(colours) {
            val clear = Color.TRANSPARENT
            val bars = if (colours.dark) SystemBarStyle.dark(clear) else SystemBarStyle.light(clear, clear)
            enableEdgeToEdge(bars, bars)
            // Seen for a moment when the phone is turned or the keyboard goes.
            window.setBackgroundDrawable(colours.surface.toArgb().toDrawable())
            onDispose {}
        }
    }

    @Composable
    private fun Content() {
        val opening by model.opening.collectAsState()
        val covered by model.covered.collectAsState()
        when (val now = opening) {
            Opening.Soon -> StartingPage()

            is Opening.Failed -> StartFailedPage(now.code, app::open)

            is Opening.Done -> {
                // Looked at itself as well: it covers in the same moment in which the app comes back.
                val covers by now.graph.autoLock.covers.collectAsState()
                PlacesOnScreen(model.places, isCovered = covers || covered) { entry ->
                    Box {
                        Shown(entry, model, now.graph)
                        if (entry.place is Place.Joining) Messages()
                    }
                }
            }
        }
    }

    /** The other screens have room for these themselves. Here they must not lie over the keys for the PIN. */
    @Composable
    private fun BoxScope.Messages() =
        DsSnackbars(model.messages, Modifier.align(Alignment.TopCenter).safeDrawingPadding())

    private companion object {
        /** After this a page says that the app is starting. */
        const val LONGEST_START_MS = 2000L
    }
}

// ---- The screens ----

/**
 * The screen of a place: **here every place gets its screen and what fills it**.
 *
 * What fills a screen comes from [Entry.keep] and lives until the person leaves the place or the app is locked; what
 * several places share while somebody works comes from [io.github.obhijatra.app.places.Places.working]. The places for
 * which [Place.isOpen] is false are only shown while somebody is working, except for the lock itself.
 */
@Composable
internal fun Shown(entry: Entry, model: MainModel, graph: AppGraph) {
    val hosts = model.hosts
    when (val place = entry.place) {
        is Place.Joining -> entry.keep { Filled(hosts.enrol.open(place.at, it)) }.screen()

        is Place.Working -> {
            // Null for the moment in which the lock is about to appear.
            val engine = graph.session.now.value.working ?: return
            when (val at = place.at) {
                is WorkPlace.NewRecord, is WorkPlace.Draft, is WorkPlace.Correction -> {
                    val holder = entry.keep { FillHolder(engine, it, hosts, Task.at(at)!!, entry.key, graph.engine) }
                    CompositionLocalProvider(LocalPhone provides graph.senses) {
                        FillScreen(holder) { LooksPanel(hosts.looks.collectAsState().value, hosts::change) }
                    }
                }

                is WorkPlace.Answers ->
                    AnswersScreen(entry.keep { AnswersHolder(engine, it, hosts, at.record, graph.engine) })

                else -> {
                    val desk = model.places.working?.keep { Desk(graph.session, engine, hosts, it) } ?: return
                    WorkScreen(entry.keep { Held(desk.hold(at, it)!!) }.holder, model.messages)
                }
            }
        }
    }
}

/** Under one name for [Entry.keep], whatever screen it is. */
private class Filled(val screen: @Composable () -> Unit)

private class Held(val holder: WorkHolder)
