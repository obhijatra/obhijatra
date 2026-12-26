// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import androidx.activity.ComponentActivity
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.ui.test.AndroidComposeUiTest
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.v2.runAndroidComposeUiTest
import io.github.obhijatra.app.core.designsystem.DsTheme
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.feature.enrol.Shell.Companion.NEW_PIN
import io.github.obhijatra.app.feature.enrol.Shell.Companion.OTHER_PIN
import io.github.obhijatra.app.sync.device.session.MadeUpApp
import io.github.obhijatra.app.sync.device.vault.newDraft
import java.nio.file.Files
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.async
import kotlinx.coroutines.cancel
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.TestCoroutineScheduler
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** The real screens, filled from a real store on a made-up phone, and used only by pressing and typing. */
@OptIn(ExperimentalTestApi::class, ExperimentalCoroutinesApi::class)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36], qualifiers = "en-rGB-w360dp-h800dp-xhdpi")
class RealScreensTest {
    private class Hand(val app: Shell, val screen: AndroidComposeUiTest<ComponentActivity>, val clock: Clock) {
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
    }

    /** The time of the made-up phone. That of the animations runs by itself. */
    private class Clock(private val scheduler: TestCoroutineScheduler) {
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

    /** A screen to look at by itself, whatever the app shows. */
    private val alone = mutableStateOf<(@Composable () -> Unit)?>(null)

    private fun onANewPhone(prepare: suspend Shell.() -> Unit = {}, use: Hand.() -> Unit) {
        val scheduler = TestCoroutineScheduler()
        val clock = Clock(scheduler)
        val folder = Files.createTempDirectory("phone").toFile()
        val app = Shell(MadeUpApp(folder, scheduler), scheduler)
        try {
            clock.waitFor {
                app.open()
                app.prepare()
            }
            runAndroidComposeUiTest<ComponentActivity> {
                setContent {
                    DsTheme {
                        val holder = app.holder
                        val screen = alone.value
                        when {
                            screen != null -> key(screen) { screen() }
                            holder != null -> key(holder) { Filled(holder) }
                            else -> Text(WORK)
                        }
                    }
                }
                Hand(app, this, clock).run {
                    rest()
                    use()
                }
            }
        } finally {
            app.close()
            app.below.scope.cancel()
            folder.deleteRecursively()
        }
    }

    @Test
    fun aNewPersonComesFromTheLanguageToTheirFormsWithACodeThatIsTyped() = onANewPhone({ server.addForm("form-1") }) {
        press("English")
        press("Type the address and code")
        write("Address of the server", "survey.example.org")
        write("Code", app.server.newCode(name = "Asim Pahar"))
        press("Continue")
        sees("Test Organisation")
        press("They are the same")
        sees("Asim Pahar")
        press("Choose a PIN")
        enter(NEW_PIN)
        press("Continue")
        enter(NEW_PIN)
        press("Save PIN and start")
        sees("Fetching your forms")
        pass(20_000)
        sees("Your forms are here")
        sees("Household visit")
        press("Go to the forms")
        sees(WORK)
        assertEquals("Asim Pahar", app.now.person?.name)
    }

    @Test
    fun aScannedCodeAsksNobodyToCompare() = onANewPhone({ go(EnrolDestination.Join) }) {
        press("Scan the code")
        press("Type it instead")
        press("Back")
        press("Scan the code")
        // What the camera hands over; Robolectric has none.
        app.at<ScanHolder>().read(app.below.link())
        rest()
        seesNo("Compare these letters")
        press("Join")
        sees("Test Collector")
        press("Stop joining")
        screen.pressInDialog("Stop joining")
        rest()
        // Nobody has chosen a language on this phone yet.
        sees("বাংলা")
        assertNull(app.now.unfinished)
    }

    @Test
    fun theLockOpensWithTheRightPinAndCountsTheWaitDown() = onANewPhone({
        joins(below.link("Asim Pahar"))
        openAgain()
    }) {
        sees("Asim Pahar")
        repeat(4) {
            enter(OTHER_PIN)
            press("Unlock")
        }
        sees("You can try again in 0:30.")
        pass(1_000)
        sees("You can try again in 0:29.")
        pass(29_000)
        seesNo("There were several wrong tries.")
        enter(NEW_PIN)
        press("Unlock")
        sees(WORK)
    }

    @Test
    fun whatWasLeftIsBroughtOverWithTheOldPin() = onANewPhone({
        server.addForm("form-1")
        joins(below.link("Asim Pahar"))
        checkNotNull(now.working).vault.newDraft(version = "form-1-v1")
        openAgain()
        at<UnlockHolder>().join()
        go(EnrolDestination.Scan)
        at<ScanHolder>().read(below.link("Asim Pahar", server.devices.values.single().account))
        at<JoinCheckHolder>().join()
        choosesPin(OTHER_PIN)
    }) {
        write("The PIN you had then", NEW_PIN)
        press("Bring them here")
        sees("Fetching your forms")
        assertTrue("said ${R.string.collect_earlier_done}" in app.told)
        pass(20_000)
        press("Go to the forms")
        sees(WORK)
    }

    @Test
    fun theOfficeEmptiesThePhoneWhileThePinIsEntered() = onANewPhone({
        joins(below.link("Asim Pahar"))
        openAgain()
    }) {
        enter("482")
        app.server.order("c-1", """{"type":"wipe","records":"send"}""", app.server.devices.values.single().id)
        clock.waitFor { app.session.device.engine(checkNotNull(app.now.person).id).sendNow() }
        pass(10 * 60_000)
        press("Scan the code")
        press("Back")
        press("Type the address and code")
        assertEquals(0, app.now.people.size)
    }

    @Test
    fun aLinkFromOutsideWaitsOnlyForTheLanguage() = onANewPhone {
        app.opensLink("Please join: ${app.below.link("Bela Nodi")}")
        rest()
        press("English")
        sees("Test Organisation")
        press("Join")
        sees("Bela Nodi")
    }

    /** The app keeps what [Enrol.open] gives it, for as long as the screen is open. */
    @Test
    fun everyScreenIsOpenedByItsName() = onANewPhone({ joins(below.link("Asim Pahar")) }) {
        val names = listOf(
            EnrolDestination.ChooseLanguage to "English",
            EnrolDestination.Join to "Scan the code",
            EnrolDestination.Scan to "Type it instead",
            EnrolDestination.TypeCode to "Address of the server",
            EnrolDestination.Unlock to "Asim Pahar",
            EnrolDestination.Earlier to "Nothing is left from before",
            EnrolDestination.FirstForms to "No forms yet"
        )
        for ((name, words) in names) {
            val shown = app.enrol.open(name, app.place)
            screen.runOnIdle { alone.value = shown }
            rest()
            sees(words)
        }
        // Without anybody at work there is nothing to show of anybody.
        clock.waitFor { app.session.lock() }
        for (name in listOf(EnrolDestination.Earlier, EnrolDestination.FirstForms)) {
            assertTrue(name.needsPin)
            assertNull(app.enrol.fill(name, app.place))
        }
    }

    private companion object {
        const val WORK = "the work of whoever is here"
    }
}
