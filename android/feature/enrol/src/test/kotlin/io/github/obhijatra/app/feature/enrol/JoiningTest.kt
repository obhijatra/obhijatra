// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import android.Manifest.permission.ACCESS_LOCAL_NETWORK
import androidx.activity.ComponentActivity
import androidx.compose.foundation.text.input.setTextAndPlaceCursorAtEnd
import androidx.compose.material3.Text
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.test.AndroidComposeUiTest
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsFocused
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performImeAction
import androidx.compose.ui.test.performTextInput
import io.github.obhijatra.app.core.strings.Language
import org.junit.Assert.assertEquals
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config

/** What the screens report on the way from the first start to the right server. */
@OptIn(ExperimentalTestApi::class)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36], qualifiers = "en-rGB-w360dp-h800dp-xhdpi")
class JoiningTest {
    private val calls = mutableListOf<String>()
    private val samples = Samples(bangla = false)

    @Test
    fun bothLanguagesCanBeChosenByTheirOwnNames() {
        val chosen = mutableListOf<Language>()
        shown({ LanguageScreen { chosen += it } }) {
            press("বাংলা")
            press("English")
        }
        assertEquals(listOf(Language.BANGLA, Language.ENGLISH), chosen)
    }

    @Test
    fun joiningIsByCameraOrByHand() {
        shown({ JoinScreen(JoinState(Samples.SECOND), recording(calls)) }) {
            press("Scan the code")
            press("Type the address and code")
            press("Back")
            goBack()
        }
        assertEquals(listOf("scan", "type", "back", "back"), calls)
    }

    @Test
    fun aWrongCodeStopsTheCameraUntilThePersonWantsItAgain() {
        var state by mutableStateOf(ScanState(Samples.SECOND))
        shown({ ScanScreen(state, recording(calls)) { Text("the camera") } }) {
            onNodeWithText("the camera").assertIsDisplayed()
            state = ScanState(Samples.SECOND, ScanProblem.OTHER_CODE)
            waitForIdle()
            assertGone("the camera")
            press("Scan again")
            press("Type it instead")
            goBack()
        }
        assertEquals(listOf("again", "type", "back"), calls)
    }

    // ---- Typing ----

    private val address = typed()
    private val code = typed()

    @Test
    fun theKeyboardLeadsFromTheAddressToTheCodeAndOn() {
        shown({ JoinTypeScreen(JoinTypeState(Samples.SECOND, address, code), recording(calls)) }) {
            field("Address of the server").performTextInput("survey.example.org")
            field("Address of the server").performImeAction()
            field("Code").assertIsFocused()
            field("Code").performTextInput("7KQ2MX4T9B")
            field("Code").performImeAction()
            press("Continue")
        }
        assertEquals(listOf("goOn", "goOn"), calls)
        assertEquals("survey.example.org", address.text.toString())
        assertEquals("7KQ2MX4T9B", code.text.toString())
    }

    @Test
    fun aWholeLinkNeedsNoCodeBesides() {
        shown({ JoinTypeScreen(JoinTypeState(Samples.SECOND, address, code), recording(calls)) }) {
            field("Code").assertExists()
            runOnIdle { address.setTextAndPlaceCursorAtEnd("https://survey.example.org/c/#e=made-up") }
            waitForIdle()
            assertGone("Code")
            onNodeWithText("The code is part of this link, so you need not type it.").assertIsDisplayed()
            field("Address of the server").performImeAction()
        }
        assertEquals(listOf("goOn"), calls)
    }

    @Test
    fun whatIsWrongHasTheFocus() {
        var problem by mutableStateOf<String?>(null)
        shown({ JoinTypeScreen(JoinTypeState(Samples.SECOND, address, code, problem), recording(calls)) }) {
            problem = "bad_code"
            waitForIdle()
            field("Code").assertIsFocused()
            problem = "bad_link"
            waitForIdle()
            field("Address of the server").assertIsFocused()
        }
    }

    // ---- The right server ----

    private fun check(
        stage: JoinStage,
        vararg expected: String,
        act: AndroidComposeUiTest<ComponentActivity>.() -> Unit
    ) {
        shown({ JoinCheckScreen(JoinCheckState(Samples.SECOND, stage), recording(calls)) }, act)
        assertEquals(expected.toList(), calls)
    }

    @Test
    fun whoeverTypedTheAddressComparesTheLetters() =
        check(samples.found.copy(fingerprint = samples.fingerprint), "different", "join") {
            // A screen reader says them one by one.
            onNodeWithContentDescription("k 7 Q d 2 m I l 0 O a b").assertExists()
            press("They are different")
            press("They are the same")
        }

    @Test
    fun afterScanningThereIsNothingToCompare() = check(samples.found, "stop", "join") {
        assertGone("Compare these letters")
        press("Cancel")
        press("Join")
    }

    @Test
    fun aNewKeyIsSomethingToAskTheOfficeAbout() =
        check(JoinStage.NewKey(samples.organisation), "trust", "stop", "stop", "stop") {
            onNodeWithText("Seven Wells Survey", substring = true).assertIsDisplayed()
            onNodeWithText("Call your office", substring = true).assertIsDisplayed()
            press("Trust the new key")
            press("Do not join now")
            press("Back")
            goBack()
        }

    @Test
    fun whileTheCodeIsOnItsWayOnlyTheWaitingCanBeEnded() =
        check(samples.found.copy(fingerprint = samples.fingerprint, joining = true), "stopWaiting", "stopWaiting") {
            // The question is answered, so neither it nor its answers are there any longer.
            assertGone("Is this the right server?", "Join", "They are the same", "They are different")
            onNodeWithText("Connecting this device").assertIsDisplayed()
            press("Cancel")
            press("Back")
        }

    @Test
    fun aUsedCodeIsNotOfferedAgain() = check(samples.found.copy(problem = "code_invalid"), "stop") {
        assertGone("Join", "Cancel", "Try again")
        press("Enter a new code")
    }

    @Test
    fun afterAnyOtherFailureTheSameCodeCanBeTriedAgain() =
        check(samples.found.copy(problem = "server_error"), "join", "stop") {
            onNodeWithText("Joining did not work").assertIsDisplayed()
            assertGone("Is this the right server?", "Join")
            press("Try again")
            press("Cancel")
        }

    @Test
    fun anAnswerThatDidNotComeCanBeAskedForAgain() =
        check(JoinStage.Unanswered(samples.address, "no_connection"), "askAgain", "stop") {
            press("Try again")
            goBack()
        }

    @Test
    fun aNetworkThatAndroidKeepsClosedIsAskedForAndThenItGoesOnByItself() {
        fun closed(stage: JoinStage, called: String) = check(stage, "stop", called) {
            onNodeWithText("Reaching the server needs your permission").assertIsDisplayed()
            assertGone("The server cannot be reached. Check your internet or Wi-Fi, then try again.")
            goBack()
            press("Continue")
            allow()
        }
        closed(JoinStage.Unanswered(samples.address, "local_network_closed"), "askAgain")
        calls.clear()
        shadowOf(RuntimeEnvironment.getApplication()).denyPermissions(ACCESS_LOCAL_NETWORK)
        closed(samples.found.copy(problem = "local_network_closed"), "join")
    }

    @Test
    fun aServerWithAnotherKeyIsNotAskedAgain() =
        check(JoinStage.Unanswered(samples.address, "wrong_site"), "stop", "stop") {
            assertGone("Try again", "Join")
            onNodeWithText("Back").performClick()
            goBack()
        }

    @Test
    fun afterDifferentLettersThereIsOnlyTheWayBack() = check(JoinStage.Different, "stop") {
        assertGone("Join", "Try again")
        goBack()
    }
}
