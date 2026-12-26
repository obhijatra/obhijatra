// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import android.app.Activity
import android.app.usage.StorageStats
import android.app.usage.StorageStatsManager
import android.content.ComponentCallbacks2
import android.content.Intent
import android.graphics.Color
import android.graphics.drawable.ColorDrawable
import android.os.Bundle
import android.os.Parcel
import android.os.Process
import android.view.MotionEvent
import android.view.WindowManager
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.v2.createEmptyComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.ViewModelProvider
import androidx.test.core.app.ActivityScenario
import androidx.test.core.app.ApplicationProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import io.github.obhijatra.app.core.designsystem.Appearance
import io.github.obhijatra.app.core.strings.Language
import io.github.obhijatra.app.core.strings.LanguageChoice
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.feature.enrol.EnrolDestination
import io.github.obhijatra.app.feature.work.WorkPlace
import io.github.obhijatra.app.places.Entry
import io.github.obhijatra.app.places.Place
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import kotlin.time.Duration.Companion.minutes
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.Robolectric
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config
import org.robolectric.shadows.ShadowLooper
import org.robolectric.util.ReflectionHelpers

/** The window of the app as Android starts, turns, hides and ends it. */
@RunWith(AndroidJUnit4::class)
@Config(sdk = [36], application = MadeUpObhijatra::class, qualifiers = "w360dp-h800dp")
class MainActivityTest {
    @get:Rule
    val compose = createEmptyComposeRule()
    private val app: MadeUpObhijatra = ApplicationProvider.getApplicationContext()
    private lateinit var scenario: ActivityScenario<MainActivity>
    private val language = Place.Joining(EnrolDestination.ChooseLanguage)
    private val join = Place.Joining(EnrolDestination.Join)

    @After
    fun close() {
        if (::scenario.isInitialized) scenario.close()
    }

    private val MainActivity.model get() = ViewModelProvider(this)[MainModel::class.java]
    private val MainActivity.entry: Entry? get() = model.places.now.value.entry

    private fun open(intent: Intent = Intent(Intent.ACTION_MAIN)) {
        scenario = ActivityScenario.launch(intent.setClass(app, MainActivity::class.java))
        waitUntil("the app has started") { app.opening.value != Opening.Soon }
    }

    private fun waitUntil(what: String, isSo: () -> Boolean) {
        app.until(what, isSo)
        ShadowLooper.idleMainLooper()
        compose.waitForIdle()
    }

    private fun waitForPlace(place: Place?) = waitUntil("somebody is at $place, not ${on { entry?.place }}") {
        ShadowLooper.idleMainLooper()
        on { entry?.place } == place
    }

    private fun <T> on(read: MainActivity.() -> T): T {
        var result: T? = null
        scenario.onActivity { result = it.read() }
        @Suppress("UNCHECKED_CAST")
        return result as T
    }

    /** Somebody has joined before and is working. */
    private fun openWorking() {
        app.run { app.below.join() }
        open()
        waitForPlace(Place.Forms)
    }

    @Test
    fun theFirstStartAsksForTheLanguage() {
        open()
        waitForPlace(language)
        compose.onNodeWithText("English").assertExists()
        compose.onNodeWithText("বাংলা").performClick()
        compose.waitForIdle()
        assertEquals(Language.BANGLA, LanguageChoice.chosen(app))
        assertEquals(join, on { entry?.place })
        assertEquals("made once, however often it is asked for", 1, app.made)
    }

    @Test
    fun whoHasChosenBeforeIsNotAskedAgain() {
        app.getSharedPreferences("obhijatra.language", 0).edit().putString("language", "bn").apply()
        open()
        waitForPlace(join)
    }

    @Test
    fun aPhoneThatCannotBeReadSaysSoAndIsTriedAgain() {
        app.below.phone.databases.fault = { throw PhoneFault(PhoneFault.Code.STORAGE_FULL) }
        open()
        compose.onNodeWithText("The app cannot start").assertExists()
        app.below.phone.databases.fault = {}
        compose.onNodeWithText("Try again").performClick()
        waitForPlace(language)
        compose.onNodeWithText("The app cannot start").assertDoesNotExist()
    }

    @Test
    fun aFaultOfTheAppIsShownAsWellAndNotAsSuch() {
        app.fault = IllegalStateException("what only a programmer understands")
        open()
        compose.onNodeWithText("The app cannot start").assertExists()
        compose.onNode(hasText("programmer", substring = true)).assertDoesNotExist()
        app.fault = null
        compose.onNodeWithText("Try again").performClick()
        waitForPlace(language)
    }

    @Test
    fun turningThePhoneKeepsTheHolders() {
        openWorking()
        on { model.places.go(Place.Working(WorkPlace.Record("r"))) }
        val before = on { entry }
        scenario.recreate()
        assertSame(before, on { entry })
        assertEquals(1, app.made)
    }

    @Test
    fun afterAndroidHasEndedTheAppThePersonIsAskedForThePinAndIsWhereTheyWere() {
        app.run { app.below.join() }
        val kept = Bundle()
        val before = Robolectric.buildActivity(MainActivity::class.java).setup()
        app.until("the app has started") { app.opening.value is Opening.Done }
        ShadowLooper.idleMainLooper()
        before.get().model.places.go(Place.Working(WorkPlace.Record("r")))
        before.pause().stop().saveInstanceState(kept).destroy()
        app.run { app.below.session.lock() }

        val after = Robolectric.buildActivity(MainActivity::class.java).setup(kept)
        app.until("it is locked") {
            ShadowLooper.idleMainLooper()
            after.get().entry?.place == Place.Lock
        }
        app.run { app.below.session.unlock(GOOD_PIN) }
        app.until("the record is open") {
            ShadowLooper.idleMainLooper()
            after.get().entry?.place == Place.Working(WorkPlace.Record("r"))
        }
        after.pause().stop().destroy()
    }

    @Test
    fun touchesKeepItOpenAndBeingAwayLocksIt() {
        openWorking()
        repeat(3) {
            app.scheduler.advanceTimeBy(10.minutes)
            on { dispatchTouchEvent(MotionEvent.obtain(0, 0, MotionEvent.ACTION_DOWN, 1f, 1f, 0)) }
        }
        app.scheduler.runCurrent()
        assertNotNull(app.below.session.now.value.working)

        scenario.moveToState(Lifecycle.State.CREATED)
        app.below.phone.sleep(16.minutes.inWholeMilliseconds)
        scenario.moveToState(Lifecycle.State.RESUMED)
        assertTrue("whoever comes back late sees nothing", app.graphNow().autoLock.covers.value)
        waitForPlace(Place.Lock)
        assertNull(app.below.session.now.value.working)
        assertFalse(app.graphNow().autoLock.covers.value || on { model.covered.value })
    }

    @Test
    fun whenNobodyIsLeftTheAppBeginsAgain() {
        openWorking()
        on { model.places.go(Place.Working(WorkPlace.Leave)) }
        val person = app.below.session.now.value.person!!.id
        app.run { app.below.session.remove(person) }
        waitUntil("somebody may join") { on { entry?.place } in listOf(language, join) }
        assertFalse(on { model.places.now.value.mayGoBack })
        assertNull(on { model.places.toText() })
    }

    @Test
    fun aSharedTextIsTakenUpOnce() {
        val link = app.below.link()
        val shared = Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, "Join: $link")
        open(shared)
        val first = on { intent }
        assertEquals("Join: $link", on { model.offer.value })
        on { model.offerTaken() }
        scenario.recreate()
        assertNull(on { model.offer.value })
        again(Intent(Intent.ACTION_SEND).putExtra(Intent.EXTRA_TEXT, "another"))
        assertEquals("another", on { model.offer.value })
        on { model.offerTaken() }
        val old = Intent(Intent.ACTION_SEND).putExtra(Intent.EXTRA_TEXT, "from the list of recent apps")
        again(old.addFlags(Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY))
        again(Intent(Intent.ACTION_SEND))
        again(Intent(Intent.ACTION_MAIN).putExtra(Intent.EXTRA_TEXT, "not shared"))
        assertNull(on { model.offer.value })
        // The scenario knows the window by the intent that it was opened with.
        on { intent = first }
    }

    @Test
    fun theWindowFollowsTheLookOfTheApp() {
        open()
        on { app.look.choose(Appearance(dark = true)) }
        compose.waitForIdle()
        assertTrue("dark", on { ground() } < 0.1)
        on { app.look.choose(Appearance(dark = false)) }
        compose.waitForIdle()
        assertTrue("light", on { ground() } > 0.8)
        assertEquals(Appearance(dark = false), Appearance.kept(app))
        // Test builds may be photographed: the pictures of the tests on an emulator are.
        assertEquals(0, on { window.attributes.flags } and WindowManager.LayoutParams.FLAG_SECURE)
    }

    @Test
    fun shortOfMemoryEmptiesWhatCanBeReadAgain() {
        openWorking()
        var emptied = 0
        val cache = app.graphNow().whenShortOfMemory { emptied++ }
        @Suppress("DEPRECATION")
        app.onTrimMemory(ComponentCallbacks2.TRIM_MEMORY_RUNNING_MODERATE)
        assertEquals(0, emptied)
        app.onTrimMemory(ComponentCallbacks2.TRIM_MEMORY_UI_HIDDEN)
        assertEquals(1, emptied)
        cache.close()
        app.onTrimMemory(ComponentCallbacks2.TRIM_MEMORY_BACKGROUND)
        assertEquals(1, emptied)
    }

    @Test
    fun whatNeedsTheWindowWaitsForItAndIsDoneOnce() {
        open()
        waitForPlace(language)
        val windows = mutableListOf<Activity>()
        scenario.moveToState(Lifecycle.State.CREATED)
        on { model.inWindow { windows += this } }
        assertEquals(emptyList<Activity>(), windows)
        scenario.moveToState(Lifecycle.State.RESUMED)
        compose.waitForIdle()
        assertEquals(1, windows.size)
        scenario.recreate()
        assertEquals("the next window does not do it again", 1, windows.size)
        on { model.inWindow { windows += this } }
        assertSame(on { this }, windows.last())
    }

    @Test
    fun aMessageIsSeenInTheLanguageOfTheAppAlsoAfterItHasLocked() {
        openWorking()
        app.getSharedPreferences("obhijatra.language", 0).edit().putString("language", "bn").apply()
        on { model.say { getString(R.string.common_close) } }
        on { model.say { getString(R.string.common_try_again) } }
        app.run { app.below.session.lock() }
        waitForPlace(Place.Lock)
        compose.onNodeWithText("আবার চেষ্টা করুন").assertExists()
        compose.onNodeWithText("বন্ধ করুন").assertDoesNotExist()
        compose.mainClock.advanceTimeBy(10_000)
        compose.onNodeWithText("আবার চেষ্টা করুন").assertDoesNotExist()
    }

    @Test
    fun theSpaceThatTheAppTakesIsWhatAndroidCounts() {
        val counted = StorageStats.CREATOR.createFromParcel(Parcel.obtain())
        ReflectionHelpers.setField(counted, "dataBytes", 123_456L)
        shadowOf(app.getSystemService(StorageStatsManager::class.java))
            .addStorageStats(app.applicationInfo.storageUuid, app.packageName, Process.myUserHandle(), counted)
        assertEquals(123_456L, app.keptBytes())
    }

    /** How light it is behind everything, from 0 to 1. */
    private fun MainActivity.ground() = Color.luminance((window.decorView.background as ColorDrawable).color)

    /** Android gives an intent to the window that is there already. */
    private fun again(intent: Intent) =
        on { InstrumentationRegistry.getInstrumentation().callActivityOnNewIntent(this, intent) }

    private fun MadeUpObhijatra.graphNow() = (opening.value as Opening.Done).graph
}
