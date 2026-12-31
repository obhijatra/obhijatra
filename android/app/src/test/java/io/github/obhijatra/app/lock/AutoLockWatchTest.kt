// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.lock

import android.app.Application
import androidx.test.ext.junit.runners.AndroidJUnit4
import io.github.obhijatra.app.sync.device.SyncEngine
import io.github.obhijatra.app.sync.device.session.MadeUpApp
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import kotlin.time.Duration.Companion.minutes
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import org.junit.runner.RunWith
import org.robolectric.annotation.Config

/** With the usual limit of 15 minutes, unless a test says otherwise. */
@RunWith(AndroidJUnit4::class)
@Config(sdk = [36], application = Application::class)
@OptIn(ExperimentalCoroutinesApi::class)
class AutoLockWatchTest {
    @get:Rule
    val folder = TemporaryFolder()

    private class Case(val test: TestScope, val app: MadeUpApp, val engine: SyncEngine, val watch: AutoLockWatch) {
        val working get() = app.session.now.value.working
        val covers get() = watch.covers.value

        fun away(minutes: Int) = app.phone.sleep(minutes.minutes.inWholeMilliseconds)
    }

    private fun working(test: suspend Case.() -> Unit) = runTest(timeout = 2.minutes) {
        val app = MadeUpApp(folder.root, testScheduler)
        try {
            val watch = AutoLockWatch(app.session, app.phone, app.scope)
            val engine = app.join()
            runCurrent()
            Case(this, app, engine, watch).test()
        } finally {
            app.scope.cancel()
        }
    }

    @Test
    fun whoeverTouchesTheScreenStaysUnlocked() = working {
        repeat(4) {
            delay(10.minutes)
            watch.used()
        }
        assertSame(engine, working)
        delay(16.minutes)
        assertNull(working)
        assertFalse("the lock screen may be seen", covers)
    }

    @Test
    fun comingBackSoonShowsWhatWasThere() = working {
        away(10)
        watch.shown()
        assertFalse(covers)
        test.runCurrent()
        assertSame(engine, working)
    }

    @Test
    fun comingBackLateShowsNothingUntilItIsLocked() = working {
        engine.vault.beforeLock { delay(2.seconds) }
        away(16)
        watch.shown()
        assertTrue("before anything else has run", covers)
        delay(1.seconds)
        assertTrue("an open form is still being saved", covers)
        delay(2.seconds)
        assertNull(working)
        assertFalse(covers)
    }

    @Test
    fun theTouchThatWakesThePhoneIsNoUse() = working {
        away(16)
        watch.used()
        assertTrue(covers)
        test.runCurrent()
        assertNull(working)
        assertFalse(covers)
    }

    @Test
    fun theClockThatWasSetBackDoesNotHelp() = working {
        away(16)
        app.phone.setClock(-60.minutes.inWholeMilliseconds)
        watch.shown()
        assertTrue(covers)
        test.runCurrent()
        assertNull(working)
    }

    @Test
    fun whatIsInUseWithoutTouchesIsShownAgain() = working {
        // Something that is recorded tells the store itself that somebody is there.
        away(10)
        engine.used()
        away(10)
        engine.used()
        watch.shown()
        assertTrue(covers)
        delay(10.seconds)
        assertSame(engine, working)
        assertFalse(covers)
        watch.shown()
        assertFalse("known from then on", covers)
    }

    @Test
    fun theAdministratorChangesTheTime() = working {
        app.server.describe("""{"lock_after_s":60}""")
        engine.sendNow()
        test.runCurrent()
        away(2)
        watch.shown()
        assertTrue(covers)
        test.runCurrent()
        assertNull(working)
        // It counts for the next who works as well, from the moment of their PIN.
        away(5)
        app.session.unlock(GOOD_PIN)
        test.runCurrent()
        watch.shown()
        assertFalse(covers)
        away(2)
        watch.shown()
        assertTrue(covers)
    }

    @Test
    fun aLockedAppNeedsNoCover() = working {
        app.session.lock()
        away(60)
        watch.shown()
        watch.used()
        assertFalse(covers)
        test.runCurrent()
        assertNull(working)
    }
}
