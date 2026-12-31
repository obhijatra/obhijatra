// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import androidx.activity.ComponentActivity
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.AndroidComposeUiTest
import androidx.compose.ui.test.ComposeUiTest
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import kotlin.math.roundToInt
import org.junit.Assert.assertEquals
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

/** What the screens with keys report: choosing a PIN, and entering it. */
@OptIn(ExperimentalTestApi::class)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36], qualifiers = "en-rGB-w360dp-h800dp-xhdpi")
class PinTest {
    private val calls = mutableListOf<String>()
    private val samples = Samples(bangla = false)

    // ---- Choosing ----

    private fun choosing(
        stage: PinStage,
        vararg expected: String,
        change: ChoosePinState.() -> ChoosePinState = { this },
        act: AndroidComposeUiTest<ComponentActivity>.() -> Unit
    ) {
        val state = ChoosePinState(Step(3, 4), samples.bela.name, stage).change()
        shown({ ChoosePinScreen(state, recording(calls)) }, act)
        assertEquals(expected.toList(), calls)
    }

    @Test
    fun givingUpAfterJoiningIsAskedOnceMore() = choosing(PinStage.WHY, "stopJoining") {
        goBack()
        onNodeWithText("Stop joining?").assertIsDisplayed()
        assertGone("Cancel")
        press("Continue")
        assertEquals(emptyList<String>(), calls)
        press("Stop joining")
        // Now it is there twice: on the page and in the question.
        onNodeWithText("Your code has been used. To join later you need a new one.").assertIsDisplayed()
        pressInDialog("Stop joining")
    }

    @Test
    fun whenGivingUpFailsThePageSaysWhy() = choosing(
        PinStage.WHY,
        change = { copy(problem = "storage_unavailable") }
    ) { onNodeWithText("The app cannot save anything on this device now.", substring = true).assertIsDisplayed() }

    @Test
    fun firstWhyAndThenTheKeys() = choosing(PinStage.WHY, "begin") { press("Choose a PIN") }

    @Test
    fun theKeysReportEachDigit() = choosing(
        PinStage.NEW,
        "digit 7",
        "digit 0",
        "erase",
        "enter",
        "back",
        change = { copy(entered = 2) }
    ) {
        onNodeWithContentDescription("2 of 6 digits entered").assertExists()
        assertGone("Choose another PIN")
        press("7")
        press("0")
        press("Erase the last digit")
        press("Continue")
        goBack()
    }

    @Test
    fun theSecondTimeOneCanBeginAgain() = choosing(
        PinStage.AGAIN,
        "startOver",
        "startOver",
        "enter",
        change = { copy(entered = 6, fault = PinFault.NOT_THE_SAME) }
    ) {
        press("Choose another PIN")
        press("Back")
        press("Save PIN and start")
    }

    @Test
    fun theOrganisationsOwnLengthIsSaid() = choosing(
        PinStage.NEW,
        change = { copy(least = 8, fault = PinFault.TOO_SHORT) }
    ) {
        assertSaid("Your organisation asks for at least 8 digits.")
        onNodeWithContentDescription("0 of 8 digits entered").assertExists()
    }

    @Test
    fun nothingInterruptsTheMakingOfTheStore() = choosing(PinStage.AGAIN, change = { copy(entered = 6, busy = true) }) {
        onNodeWithText("5").assertIsNotEnabled()
        onNodeWithText("Choose another PIN").assertIsNotEnabled()
        goBack()
    }

    // ---- Unlocking ----

    private fun unlocking(
        vararg expected: String,
        change: UnlockState.() -> UnlockState = { this },
        act: AndroidComposeUiTest<ComponentActivity>.() -> Unit
    ) {
        shown({ UnlockScreen(samples.unlock.change(), recording(calls)) }, act)
        assertEquals(expected.toList(), calls)
    }

    @Test
    fun aPinIsEntered() = unlocking("digit 4", "unlock", change = { copy(entered = 5) }) {
        assertGone("Someone else")
        press("4")
        press("Unlock")
    }

    @Test
    fun anotherPersonIsChosenFromTheList() = unlocking(
        "choose 2",
        change = { copy(people = listOf(samples.bela, samples.asim)) }
    ) {
        press("Someone else")
        onNodeWithContentDescription("Chosen").assertExists()
        press(samples.asim.name)
        assertGone("Who is working?")
    }

    @Test
    fun onePersonMoreNeedsACode() = unlocking("join", change = { copy(people = listOf(samples.bela, samples.asim)) }) {
        press("Someone else")
        press("Add a person")
    }

    @Test
    fun theSecondPersonOnAPhoneNeedNotWaitForTheFirst() = unlocking("join") { press("Add a person") }

    @Test
    fun theLanguageCanBeChangedAtTheLock() = unlocking("language BANGLA") {
        press("Language")
        press("বাংলা")
        // Android builds the screen again now, and the choice must not open with it.
        assertGone("বাংলা")
    }

    @Test
    fun whoeverForgotThePinHearsWhatIsLost() = unlocking("join", change = { copy(drafts = 2) }) {
        press("I forgot my PIN")
        onNodeWithText("2 drafts can only be opened with the forgotten PIN.").assertIsDisplayed()
        press("Enter a new code")
    }

    @Test
    fun afterManyWrongTriesTheKeysWait() = unlocking(change = { copy(triesLeft = 5, waitMs = 272_000) }) {
        onNodeWithText("There were several wrong tries. You can try again in 4:32.").assertIsDisplayed()
        onNodeWithText("5").assertIsNotEnabled()
        press("5")
    }

    @Test
    fun aFewTriesAreCountedAndManyAreNot() {
        unlocking(change = { copy(triesLeft = 9) }) {
            assertSaid("This PIN is not right. Try again.")
        }
        unlocking(change = { copy(triesLeft = 1) }) {
            assertSaid("1 try left")
        }
    }

    @Test
    fun theLastTriesAreSaidBeforeAnybodyTypes() {
        val warning = "You have 1 try left; after that, what is on this device can no longer be opened."
        unlocking("digit 5", change = { copy(triesFromBefore = 1) }) {
            onNodeWithText("Enter your PIN").assertIsDisplayed()
            onNodeWithText(warning).assertIsDisplayed()
            assertGone("This PIN is not right. $warning")
            press("5")
        }
        calls.clear()
        // Also while the wait counts down, and not while there are many.
        unlocking(change = { copy(triesFromBefore = 5, waitMs = 272_000) }) {
            onNodeWithText("You have 5 tries left", substring = true).assertIsDisplayed()
            onNodeWithText("You can try again in 4:32.", substring = true).assertIsDisplayed()
        }
        unlocking(change = { copy(triesFromBefore = 6) }) {
            onNodeWithText("tries left", substring = true).assertDoesNotExist()
        }
    }

    @Test
    @Config(qualifiers = "w320dp-h640dp")
    fun theLastTriesAreReadFirstOnASmallPhoneWithLargeLetters() {
        RuntimeEnvironment.setFontScale(2f)
        unlocking(change = { copy(triesFromBefore = 1) }) {
            onNodeWithText("You have 1 try left", substring = true).assertIsDisplayed()
        }
        // Without a warning it is the end of the keys that is in sight.
        unlocking { onNodeWithContentDescription("Unlock").assertIsDisplayed() }
    }

    @Test
    fun aDamagedNameIsSaid() = unlocking(
        change = { copy(person = samples.nameless, people = listOf(samples.asim, samples.nameless)) }
    ) {
        onNodeWithText("This name cannot be read any more").assertIsDisplayed()
        press("Someone else")
        onAllNodesWithText("This name cannot be read any more").assertCountEquals(2)
    }

    @Test
    fun aLostPinLeavesOnlyANewCode() = unlocking("join", change = { copy(pinLost = true, unsent = samples.unsent) }) {
        assertGone("5", "Enter your PIN", "I forgot my PIN")
        onNodeWithText("3 records waiting to be sent").assertIsDisplayed()
        press("Enter a new code")
    }

    @Test
    fun afterTooLongWithoutNewsThePhoneHasToConnectFirst() =
        unlocking("connect", change = { copy(offlineTooLong = true) }) {
            assertGone("5", "Enter your PIN")
            press("Connect now")
        }

    // ---- A phone that is held sideways, or very small ----

    /** What somebody sees who has pressed the key at the end of the PIN on a phone without room for everything. */
    private fun answered(before: @Composable () -> Unit, after: @Composable () -> Unit, vararg news: String) {
        for ((phone, letters) in listOf("w800dp-h360dp" to 1f, "w640dp-h320dp" to 1.3f, "w320dp-h470dp" to 2f)) {
            RuntimeEnvironment.setQualifiers("en-rGB-$phone-xhdpi")
            RuntimeEnvironment.setFontScale(letters)
            var isAnswered by mutableStateOf(false)
            shown({ if (isAnswered) after() else before() }) {
                waitForIdle()
                isAnswered = true
                waitForIdle()
                for (words in news) assertWhole(words)
            }
        }
    }

    private fun ComposeUiTest.assertWhole(words: String) {
        val node = onNode(hasText(words) or hasContentDescription(words, substring = true)).fetchSemanticsNode()
        assertEquals("How much is seen of: $words", node.size.height, node.boundsInRoot.height.roundToInt())
    }

    @Composable
    private fun NewPin(change: ChoosePinState.() -> ChoosePinState) =
        ChoosePinScreen(ChoosePinState(Step(3, 4), samples.bela.name, PinStage.NEW).change(), recording(calls))

    @Composable
    private fun Unlock(change: UnlockState.() -> UnlockState) = UnlockScreen(samples.unlock.change(), recording(calls))

    @Test
    fun aWrongPinIsSeenOnEveryPhone() = answered(
        { Unlock { copy(entered = 6, busy = true) } },
        { Unlock { copy(triesLeft = 8) } },
        "This PIN is not right. Try again.",
        "0 of 6 digits entered"
    )

    @Test
    fun whyANewPinIsRefusedIsSeenOnEveryPhone() = answered(
        { NewPin { copy(entered = 6) } },
        { NewPin { copy(fault = PinFault.TOO_SIMPLE) } },
        "This PIN is easy to guess."
    )

    @Test
    fun thatTheNewPinIsAskedForOnceMoreIsSeenOnEveryPhone() = answered(
        { NewPin { copy(entered = 6) } },
        { NewPin { copy(stage = PinStage.AGAIN) } },
        "The new PIN once more",
        "0 of 6 digits entered"
    )

    @Test
    @Config(qualifiers = "w800dp-h360dp")
    fun allKeysAreInSightOnAPhoneHeldSideways() = unlocking("digit 1", "digit 0", "unlock", change = {
        copy(entered = 5)
    }) {
        for (key in listOf("1", "0", "Unlock", "I forgot my PIN", "5 of 6 digits entered")) assertWhole(key)
        press("1")
        press("0")
        press("Unlock")
    }

    // ---- Initials ----

    @Test
    fun initialsAreWholeLettersInBothScripts() {
        assertEquals("BN", initials("Bela Nodi"))
        assertEquals("SM", initials("  srabani Akashlina  Meghmala "))
        assertEquals("B", initials("Bela"))
        assertEquals("বেন", initials("বেলা নদী"))
        assertEquals("শ্রামে", initials("শ্রাবণী আকাশলীনা মেঘমালা"))
        assertEquals("", initials("  "))
    }
}
