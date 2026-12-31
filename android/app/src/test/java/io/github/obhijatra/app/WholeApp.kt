// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import android.content.Intent
import android.os.Bundle
import androidx.compose.ui.semantics.ProgressBarRangeInfo
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.junit4.v2.createEmptyComposeRule
import androidx.lifecycle.ViewModelProvider
import androidx.test.core.app.ApplicationProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import com.github.takahirom.roborazzi.ExperimentalRoborazziApi
import com.github.takahirom.roborazzi.RoborazziOptions
import com.github.takahirom.roborazzi.RoborazziTaskType
import com.github.takahirom.roborazzi.captureScreenRoboImage
import io.github.obhijatra.app.core.designsystem.testing.faultsForEveryone
import io.github.obhijatra.app.core.strings.Language
import io.github.obhijatra.app.core.strings.LanguageChoice
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.feature.work.WorkPlace
import io.github.obhijatra.app.places.Place
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import java.util.concurrent.TimeUnit
import kotlin.time.Duration
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.Duration.Companion.minutes
import kotlin.time.Duration.Companion.seconds
import kotlin.time.TimeSource
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.runner.RunWith
import org.robolectric.Robolectric
import org.robolectric.RuntimeEnvironment
import org.robolectric.android.controller.ActivityController
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode
import org.robolectric.shadows.ShadowLooper

/**
 * The whole app in one process: the real window, screens, form engine and store. Only the phone below them and the
 * server are made up. Tests do what a person does, and look at what is on the screen then.
 */
@RunWith(AndroidJUnit4::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [36], application = MadeUpObhijatra::class, qualifiers = "w360dp-h800dp-xhdpi")
internal abstract class WholeApp {
    @get:Rule
    val compose = createEmptyComposeRule()
    protected val app: MadeUpObhijatra = ApplicationProvider.getApplicationContext()
    protected val server get() = app.below.server
    protected val session get() = app.below.session
    protected lateinit var window: ActivityController<MainActivity>
        private set

    private val faults = mutableListOf<String>()

    protected val hand = object : Fingers(compose, app) {
        override fun waitUntil(what: String, isSo: () -> Boolean) = app.until(what) {
            idle()
            isSo()
        }

        override fun goBack() {
            // A person sees where they are before they press it.
            settle()
            window.get().onBackPressedDispatcher.onBackPressed()
            idle()
        }

        override fun failed(why: Throwable) {
            app.waited?.let(why::addSuppressed)
            why.addSuppressed(whatEveryThreadDoes())
            // Whatever goes wrong here must not take the place of the failure itself.
            try {
                why.addSuppressed(howTheListsStand(session, model.places))
                shoot("failed")
            } catch (e: Throwable) {
                why.addSuppressed(e)
            }
        }
    }

    @After
    fun close() {
        if (::window.isInitialized) window.pause().stop().destroy()
        app.waited?.let { throw it }
    }

    private fun idle() {
        ShadowLooper.idleMainLooper()
        // A test that listens to the app lets its time go on step by step, also while it waits for something.
        if (!compose.mainClock.autoAdvance) compose.mainClock.advanceTimeByFrame()
        compose.waitForIdle()
    }

    // ---- What Android does ----

    protected fun open(intent: Intent = Intent(Intent.ACTION_MAIN), saved: Bundle? = null) {
        window = Robolectric.buildActivity(MainActivity::class.java, intent)
        // Not setup(), which only knows the first start.
        if (saved == null) window.setup() else window.setup(saved)
        hand.until("the app has started") { app.opening.value is Opening.Done }
    }

    /** Turns the phone. Android makes the window anew then, as it does after a change of the language. */
    protected fun turn(qualifiers: String? = null) {
        if (qualifiers != null) RuntimeEnvironment.setQualifiers(qualifiers)
        window.recreate()
        idle()
    }

    /** What Android keeps of the app when it needs the memory for another one, and ends it. */
    protected fun endedByAndroid(): Bundle {
        val kept = Bundle()
        // It never does so while the app is on the screen, nor at the moment in which it leaves it. What is saved then
        // is saved on several threads, and for some of them only real time counts.
        window.pause().stop()
        val left = TimeSource.Monotonic.markNow()
        app.until("a second has gone by") { left.elapsedNow() > 1.seconds && isStored(model.places) }
        window.saveInstanceState(kept).destroy()
        app.endAndStartAgain()
        return kept
    }

    /** From Android 13 on Android itself does this when an app changes its language. */
    protected fun afterChoosing(language: Language) {
        assertEquals(language, LanguageChoice.chosen(app))
        turn()
    }

    /** Another app hands over a text. */
    protected fun share(text: String, change: Intent.() -> Unit = {}) {
        val intent = Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, text)
        window.newIntent(intent.apply(change))
        idle()
    }

    /** The app leaves the screen, and comes back after a while. */
    protected fun away(meanwhile: () -> Unit) {
        window.pause().stop()
        meanwhile()
        window.start().resume()
        idle()
    }

    // ---- What a person does ----

    protected fun publishWaterPoints() {
        server.addForm(
            "form-1",
            """{"name":"${WaterPoint.title.english}","titles":{"bn":"${WaterPoint.title.bangla}"}}""",
            WaterPoint.xform
        )
    }

    /** Somebody has joined some time ago, and opens the app where the forms are. */
    protected fun works(name: String = "Rahima Khatun", language: Language = Language.ENGLISH) {
        val code = if (language == Language.BANGLA) "bn" else "en"
        app.getSharedPreferences("obhijatra.language", 0).edit().putString("language", code).apply()
        publishWaterPoints()
        app.run { app.below.join(name) }
        open()
        arrivesAt(WorkPlace.Main.FORMS)
    }

    /** Begins a record and gives the first answer, so that the second question is there. */
    protected fun beginsARecord(name: String = "Three Palms") = hand.run {
        pressRow(word(WaterPoint.title))
        answer(WaterPoint.name, name)
        sees(WaterPoint.works)
    }

    /** Leaves out what may be left out, from the page that is shown to the end. */
    protected fun fillsInTheRest() = hand.run {
        while (true) {
            until("a page of the form is there") { shows(R.string.common_next) || shows(R.string.fill_end) }
            if (shows(R.string.fill_end)) break
            val page = onTheScreen()
            press(R.string.common_next)
            // The engine has a thread of its own, so the old page and its button stay for a moment.
            until("the next page is there") { onTheScreen() != page }
            settle()
        }
        finish(R.string.fill_finalise, R.string.collect_finished)
    }

    protected val model get() = ViewModelProvider(window.get())[MainModel::class.java]

    protected val place: Place? get() = model.places.now.value.entry?.place

    protected fun arrivesAt(to: WorkPlace) = arrivesAt(Place.Working(to))

    protected fun arrivesAt(to: Place) = hand.until("somebody is at $to, not at $place") { place == to }

    /** Chooses a PIN and is with the first forms afterwards. */
    protected fun choosesPin(pin: String = GOOD_PIN) = hand.run {
        press(R.string.collect_pin_choose)
        sees(R.string.collect_pin_new)
        enter(pin)
        press(R.string.common_continue)
        sees(R.string.collect_pin_again)
        enter(pin)
        press(R.string.collect_pin_save)
    }

    protected fun unlocks(pin: String = GOOD_PIN) = hand.run {
        until("the lock is there") { place == Place.Lock }
        enter(pin)
        press(R.string.collect_unlock)
        until("the lock is gone") { place != Place.Lock }
    }

    protected fun lock() {
        app.run(inRealTime = true) { session.lock() }
        hand.until("the lock is there") { place == Place.Lock }
    }

    /** Everything that waits is sent, and what is new is fetched. */
    protected fun exchange() {
        app.run { session.now.value.working!!.sendNow() }
        idle()
    }

    protected fun goTo(place: WorkPlace) {
        model.hosts.go(place, instead = false)
        arrivesAt(place)
    }

    /** Time goes by, and the main thread is as free for what comes meanwhile as it is on a phone. */
    protected fun passes(time: Duration) {
        // A quarter of an hour is over here before the threads that save an answer have done it once.
        if (time > 1.minutes) hand.until("what was entered is stored") { isStored(model.places) }
        // Longer ones would be over before the main thread had its turn.
        val step = if (time > 1.minutes) 1.seconds else time / 10
        repeat((time / step).toInt()) {
            app.later(step)
            ShadowLooper.idleMainLooper(step.inWholeMilliseconds, TimeUnit.MILLISECONDS)
        }
        idle()
    }

    /** What was begun comes to its end: pictures that are read, movements, lists that hear of something new. */
    protected fun settle() {
        passes(200.milliseconds)
        val turns = SemanticsMatcher.expectValue(
            SemanticsProperties.ProgressBarRangeInfo,
            ProgressBarRangeInfo.Indeterminate
        )
        hand.until("nothing is on its way any more") { compose.onAllNodes(turns).fetchSemanticsNodes().isEmpty() }
    }

    /** What not everybody could read or press on the screen, for [allCanUseIt]. An address has no place to break. */
    protected fun lookFor(where: String) {
        settle()
        faults += compose.faultsForEveryone(mayBreak = { "://" in it }).map { "$where: $it" }
    }

    protected fun allCanUseIt() = assertEquals("", faults.joinToString("\n"))

    /** Whatever lies on the screen now, sheets and questions included; see build/outputs/roborazzi. */
    @OptIn(ExperimentalRoborazziApi::class)
    protected fun shoot(name: String) {
        idle()
        captureScreenRoboImage(
            "build/outputs/roborazzi/${javaClass.simpleName}-$name.png",
            RoborazziOptions(taskType = RoborazziTaskType.Record)
        )
    }
}
