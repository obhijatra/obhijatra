// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import androidx.activity.ComponentActivity
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.AndroidComposeUiTest
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.v2.runAndroidComposeUiTest
import io.github.obhijatra.app.core.designsystem.DsTheme
import java.nio.file.Files
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.async
import kotlinx.coroutines.cancel
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.TestCoroutineScheduler

/** Somebody with the real screens, which are filled from a real store on a made-up phone. */
@OptIn(ExperimentalTestApi::class)
internal class Hand(val app: Shell, val screen: AndroidComposeUiTest<ComponentActivity>, val clock: Clock) {
    /** A screen to look at by itself, whatever the app shows. */
    var alone by mutableStateOf<(@Composable () -> Unit)?>(null)

    /** Lets the app and the screen come to rest. What has to wait for a time only comes with [pass]. */
    fun rest() = repeat(4) {
        app.quiet()
        screen.waitForIdle()
    }

    fun pass(ms: Long) {
        clock.pass(ms)
        rest()
    }

    fun press(words: String) {
        screen.press(words)
        rest()
    }

    fun enter(pin: String) = pin.forEach { press("$it") }

    fun write(label: String, text: String) {
        screen.field(label).performTextInput(text)
        rest()
    }

    fun sees(words: String) = screen.onNodeWithText(words, substring = true).assertIsDisplayed()

    fun seesNo(vararg words: String) = screen.assertGone(*words)

    companion object {
        const val WORK = "the work of whoever is here"
    }
}

/** The time of the made-up phone. That of the animations runs by itself. */
@OptIn(ExperimentalCoroutinesApi::class)
internal class Clock(private val scheduler: TestCoroutineScheduler) {
    private val scope = CoroutineScope(StandardTestDispatcher(scheduler) + SupervisorJob())

    fun pass(ms: Long) {
        scheduler.advanceTimeBy(ms)
        scheduler.runCurrent()
    }

    fun waitFor(work: suspend () -> Unit) {
        val done = scope.async { work() }
        while (!done.isCompleted) pass(100)
        done.getCompleted()
    }
}

/** Opens the app with its real screens on a new phone. [onANewPhone] does the same without screens. */
@OptIn(ExperimentalTestApi::class)
internal fun inTheHand(prepare: suspend Shell.() -> Unit = {}, use: Hand.() -> Unit) {
    val scheduler = TestCoroutineScheduler()
    val clock = Clock(scheduler)
    val folder = Files.createTempDirectory("phone").toFile()
    val app = Shell(folder, scheduler)
    try {
        clock.waitFor {
            app.open()
            app.prepare()
        }
        runAndroidComposeUiTest<ComponentActivity> {
            val hand = Hand(app, this, clock)
            setContent {
                DsTheme {
                    val holder = app.holder
                    val screen = hand.alone
                    when {
                        screen != null -> key(screen) { screen() }
                        holder != null -> key(holder) { Filled(holder) }
                        else -> Text(Hand.WORK)
                    }
                }
            }
            hand.rest()
            hand.use()
        }
    } finally {
        app.close()
        app.below.scope.cancel()
        folder.deleteRecursively()
    }
}
