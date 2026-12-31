// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import androidx.activity.ComponentActivity
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.AndroidComposeUiTest
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsFocused
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performImeAction
import androidx.compose.ui.test.performTextInput
import org.junit.Assert.assertEquals
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** What the screens report about records from before, and about the first forms. */
@OptIn(ExperimentalTestApi::class)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36], qualifiers = "en-rGB-w360dp-h800dp-xhdpi")
class FormsTest {
    private val calls = mutableListOf<String>()
    private val samples = Samples(bangla = false)

    // ---- Records from before ----

    private val pin = typed()

    private fun earlier(
        stage: EarlierStage,
        vararg expected: String,
        change: EarlierState.() -> EarlierState = { this },
        act: AndroidComposeUiTest<ComponentActivity>.() -> Unit
    ) {
        val state = EarlierState(samples.left, stage, pin).change()
        shown({ EarlierScreen(state, recording(calls)) }, act)
        assertEquals(expected.toList(), calls)
    }

    @Test
    fun onlyThePersonCanSayWhoseTheyAre() = earlier(EarlierStage.WHO, "itIsSomebodyElse", "itIsMe", "later", "later") {
        press("No, somebody else")
        press("Yes, this is me")
        press("Decide later")
        goBack()
    }

    @Test
    fun theOldPinIsTypedInEitherKindOfDigits() = earlier(EarlierStage.PIN, "bring", "bring", "forgotten") {
        onNodeWithText("Bring them here").assertIsNotEnabled()
        field("The PIN you had then").performTextInput("৪৭ x1১-0")
        field("The PIN you had then").performImeAction()
        assertEquals("47110", pin.text.toString())
        press("Bring them here")
        press("I forgot my PIN")
    }

    @Test
    fun nothingInterruptsTheMoving() = earlier(
        EarlierStage.PIN,
        change = { copy(busy = true, moved = Moved(2, 6)) }
    ) {
        assertProgress("Bringing them here", "2 of 6")
        assertGone("I forgot my PIN", "Bring them here", "Decide later")
        onNodeWithContentDescription("Back").assertDoesNotExist()
        goBack()
    }

    @Test
    fun aWrongPinIsInSightAndCanBeTypedAgainAtOnce() {
        var state by mutableStateOf(EarlierState(samples.left, EarlierStage.PIN, pin))
        shown({ EarlierScreen(state, recording(calls)) }) {
            state = state.copy(wrongPin = "wrong_pin")
            waitForIdle()
            field("The PIN you had then").assertIsFocused().assertIsDisplayed()
        }
    }

    @Test
    fun theLastTriesOfTheOldPinAreSaid() {
        val warning = "after that, the drafts and records from before can no longer be opened."
        earlier(EarlierStage.PIN, change = { copy(left = samples.left.copy(triesLeft = 1)) }) {
            onNodeWithText("You have 1 try left; $warning").assertIsDisplayed()
        }
        earlier(EarlierStage.PIN, change = { copy(left = samples.left.copy(triesLeft = 6)) }) {
            onNodeWithText(warning, substring = true).assertDoesNotExist()
        }
    }

    @Test
    fun withoutThePinTheFinishedRecordsStillReachTheOffice() =
        earlier(EarlierStage.WITHOUT_PIN, "remembered", "bringFinished") {
            press("I remember the PIN")
            press("Send the finished records")
        }

    @Test
    fun aStoreThatNoPinOpensDoesNotAskForOne() = earlier(
        EarlierStage.WITHOUT_PIN,
        change = { copy(left = samples.left.copy(name = "", drafts = 0, canOpen = false)) }
    ) {
        assertGone("I remember the PIN", "Name")
        onNodeWithText("These records are finished and can still be sent to the office.").assertIsDisplayed()
    }

    @Test
    fun afterTooManyWrongPinsNobodyReadsThatNothingIsMissing() = earlier(
        EarlierStage.WITHOUT_PIN,
        "later",
        change = { copy(left = null, wrongPin = "pin_locked") }
    ) {
        assertGone("Nothing is left from before", "Everything you made on this device is in the app.")
        onNodeWithText("the drafts from before can no longer be opened", substring = true).assertIsDisplayed()
        // Nothing waits here, so nothing is promised.
        onNodeWithText("can still be sent", substring = true).assertDoesNotExist()
        press("Go to the forms")
    }

    @Test
    fun draftsThatNoPinOpensAreNotKeptForAnybody() = earlier(
        EarlierStage.WITHOUT_PIN,
        "bringFinished",
        change = { copy(left = samples.left.copy(canOpen = false)) }
    ) {
        onNodeWithText("the drafts from before can no longer be opened", substring = true).assertIsDisplayed()
        onNodeWithText("in case you remember the PIN", substring = true).assertDoesNotExist()
        press("Send the finished records")
    }

    @Test
    fun beforeThePhoneHasLookedNothingIsClaimed() = earlier(
        EarlierStage.WITHOUT_PIN,
        change = { copy(left = null, looked = false) }
    ) {
        assertGone("Nothing is left from before", "Go to the forms", "Send the finished records")
    }

    @Test
    fun whatIsLeftAndCannotBeReadKeepsNobodyFromTheForms() = earlier(
        EarlierStage.WITHOUT_PIN,
        "later",
        change = { copy(left = null, looked = false, problem = "storage_unavailable") }
    ) {
        assertGone("Nothing is left from before")
        press("Go to the forms")
    }

    // ---- The first forms ----

    private fun firstForms(
        state: FirstFormsState,
        vararg expected: String,
        act: AndroidComposeUiTest<ComponentActivity>.() -> Unit
    ) {
        shown({ FirstFormsScreen(state, recording(calls)) }, act)
        assertEquals(expected.toList(), calls)
    }

    private val coming = FirstFormsState(
        Step(4, 4),
        samples.bela.name,
        listOf(
            ComingForm("Care of wells", ready = true),
            ComingForm("School visit", ready = false, missing = 1_800_000)
        ),
        fetched = 2_400_000,
        whole = 4_200_000
    )

    @Test
    fun nobodyHasToWaitForTheForms() = firstForms(coming, "goToForms", "goToForms") {
        assertGone("Look again now")
        assertProgress("Fetched so far", "2.4 MB of 4.2 MB")
        press("Go to the forms")
        goBack()
    }

    @Test
    fun whatWaitsForWifiCanBeFetchedAllTheSame() {
        val held = coming.copy(metered = true, forms = coming.forms.orEmpty().map { it.copy(held = !it.ready) })
        firstForms(held, "fetchOverMobileData") {
            assertGone("Fetching your forms")
            // Nothing goes over mobile data before somebody says so.
            assertGone("This goes over mobile data. Your operator may charge you for it.")
            onNodeWithText("Large files wait for Wi-Fi").assertExists()
            press("Fetch over mobile data now")
        }
    }

    @Test
    fun withoutAConnectionOneCanLookAgain() = firstForms(coming.copy(offline = true), "lookNow") {
        assertGone("Fetching your forms")
        onNodeWithText("Your forms are not here yet").assertIsDisplayed()
        onNodeWithText("Waiting for a connection").assertIsDisplayed()
        press("Look again now")
    }

    @Test
    fun nobodyIsToldThatAServerIsAskedWhichCannotBeReached() =
        firstForms(coming.copy(forms = null, fetched = 0, whole = 0, offline = true)) {
            assertGone("Asking the server", "Fetched so far")
        }

    @Test
    fun whenAllIsHereThereIsNothingLeftToFetch() =
        firstForms(coming.copy(forms = coming.forms.orEmpty().map { it.copy(ready = true) }, offline = true)) {
            onNodeWithText("Your forms are here").assertIsDisplayed()
            assertGone("Fetched so far", "Look again now")
        }

    @Test
    fun aFormHasItsNameInTheLanguageOfTheScreen() {
        val names = mapOf("en" to "Looking after wells", "bn" to "কুয়ার যত্ন")
        val forms = listOf(ComingForm("Care of wells", ready = true, titles = names), ComingForm("School visit", true))
        firstForms(coming.copy(forms = forms)) {
            onNodeWithText("Looking after wells").assertIsDisplayed()
            onNodeWithText("School visit").assertIsDisplayed()
            assertGone("Care of wells")
        }
    }

    @Test
    fun whoeverHasNoFormYetIsToldWhomToAsk() = firstForms(coming.copy(forms = emptyList()), "lookNow") {
        onNodeWithText("No forms yet").assertIsDisplayed()
        press("Look again now")
    }
}
