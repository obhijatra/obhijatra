// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import android.content.Intent
import android.os.SystemClock
import android.util.Log
import androidx.test.core.app.ApplicationProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import androidx.test.uiautomator.By
import androidx.test.uiautomator.UiDevice
import androidx.test.uiautomator.Until
import io.github.obhijatra.app.core.strings.R
import java.io.ByteArrayOutputStream
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith

/**
 * The app as it is after it was installed, opened as from the list of apps: with Android's own key store and database,
 * and seen from outside. A phone on which somebody has worked already begins elsewhere, so this runs on its own.
 */
@RunWith(AndroidJUnit4::class)
class StartTest {
    private val app = ApplicationProvider.getApplicationContext<ObhijatraApp>()
    private val phone = UiDevice.getInstance(InstrumentationRegistry.getInstrumentation())

    @Test
    fun theFirstScreenShowsAndIsThereAgainAfterTheAppWasLeft() {
        val asked = SystemClock.uptimeMillis()
        open()
        // Here the app makes its keys and its database, which it does only once.
        val opened = runBlocking { withTimeout(LIMIT) { app.opening.first { it != Opening.Soon } } }
        val took = SystemClock.uptimeMillis() - asked
        assertTrue("$opened", opened is Opening.Done)
        waitForTheFirstScreen()
        // android/tools/first_path.sh prints this line, and how long a start takes when the app is not in memory.
        val all = SystemClock.uptimeMillis() - asked
        Log.i("StartTest", "what is stored was open after $took ms, the first screen was there after $all ms")

        phone.pressHome()
        assertTrue("The app stayed in front", phone.wait(Until.gone(By.pkg(app.packageName)), LIMIT))
        open()
        waitForTheFirstScreen()
    }

    private fun open() {
        val launch = checkNotNull(app.packageManager.getLaunchIntentForPackage(app.packageName))
        app.startActivity(launch.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
    }

    /** It asks for the language, in both of them. */
    private fun waitForTheFirstScreen() {
        for (question in listOf(R.string.android_language_ask_bangla, R.string.android_language_ask_english)) {
            val isThere = phone.wait(Until.hasObject(By.pkg(app.packageName).text(app.getString(question))), LIMIT)
            if (!isThere) throw AssertionError("The first screen did not show. Instead:\n${onTheScreen()}")
        }
    }

    private fun onTheScreen() = ByteArrayOutputStream().also(phone::dumpWindowHierarchy).toString("UTF-8")

    private companion object {
        /** An emulator without a real graphics chip is far slower than a phone. */
        val LIMIT = 60.seconds.inWholeMilliseconds
    }
}
