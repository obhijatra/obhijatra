// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.ComposeUiTest
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.hasAnyAncestor
import androidx.compose.ui.test.hasClickAction
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.isDialog
import androidx.compose.ui.test.isSelectable
import androidx.compose.ui.test.isToggleable
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import io.github.obhijatra.app.core.designsystem.Appearance
import io.github.obhijatra.app.core.strings.Language
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.errorWords
import org.junit.Assert.assertEquals
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

/** What pressing something on the screens below the four main ones does. */
@OptIn(ExperimentalTestApi::class)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36])
class PressingOtherScreensTest {
    private val gone = mutableListOf<WorkPlace>()
    private val done = mutableListOf<String>()
    private val inDialog = hasAnyAncestor(isDialog())

    private val recordActions = RecordActions(
        go = { gone += it },
        back = { done += "back" },
        sendAgain = { done += "again" },
        sendAs = { done += "as $it" }
    )

    private fun recordScreen(page: RecordPage, act: ComposeUiTest.() -> Unit) =
        onScreen({ RecordScreen(RecordScreenState(page = Loaded.Here(page)), recordActions) }, act)

    private val sent = record("d", Stage.SENT, "Kajol’s household")
    private val refused = record("a", Stage.ATTENTION, "Mokbul’s household", reason = "unknown_form")

    @Test
    fun `a record leads to its answers, its keys and its correction`() {
        recordScreen(RecordPage(sent, "wells", endToEnd = true, mayCorrect = true)) {
            press(said(R.string.collect_answers))
            press(said(R.string.collect_keys_see))
            press(said(R.string.collect_correct))
            onNode(hasContentDescription(said(R.string.common_back))).performClick()
        }
        assertEquals(listOf(WorkPlace.Answers("d"), WorkPlace.Keys("wells"), WorkPlace.Correction("d")), gone)
        assertEquals(listOf("back"), done)
    }

    @Test
    fun `a correction and the record before it lead to each other`() {
        recordScreen(RecordPage(sent, "wells", isCorrection = true, corrects = "before")) {
            press(said(R.string.android_record_before))
        }
        recordScreen(RecordPage(sent, "wells", correction = CorrectionOf("after", finished = true))) {
            press(said(R.string.collect_correction_see))
        }
        assertEquals(listOf<WorkPlace>(WorkPlace.Record("before"), WorkPlace.Record("after")), gone)
    }

    @Test
    fun `a correction that was begun goes on and is not begun twice`() {
        recordScreen(RecordPage(sent, "wells", correction = CorrectionOf("c", finished = false), mayCorrect = true)) {
            onNode(hasText(said(R.string.collect_correct))).assertDoesNotExist()
            press(said(R.string.collect_correct_go_on))
        }
        assertEquals(listOf<WorkPlace>(WorkPlace.Draft("c")), gone)
    }

    @Test
    fun `nobody is told that a refused record is tried again by itself`() {
        val waiting = record("b", Stage.WAITING, "Asim’s household")
        val words = RuntimeEnvironment.getApplication()
        val (byItself, byHand) = listOf(true, false).map { words.errorWords("server_error", it) }
        for ((record, right, wrong) in listOf(Triple(waiting, byItself, byHand), Triple(refused, byHand, byItself))) {
            val state = RecordScreenState(page = Loaded.Here(RecordPage(record, "wells")), problem = "server_error")
            onScreen({ RecordScreen(state, recordActions) }) {
                onNode(hasText(right)).assertIsDisplayed()
                onNode(hasText(wrong)).assertDoesNotExist()
            }
        }
    }

    @Test
    fun `once it is corrected, a record no longer says that it has issues`() {
        val page = RecordPage(sent.copy(review = Review.HAS_ISSUES), "wells", note = "Too deep?")
        recordScreen(page) { onNode(hasText(said(R.string.collect_review_has_issues))).assertExists() }
        recordScreen(page.copy(correction = CorrectionOf("after", finished = true))) {
            onNode(hasText(said(R.string.collect_review_has_issues))).assertDoesNotExist()
            onNode(hasText(said(R.string.collect_corrected_short))).assertExists()
        }
    }

    @Test
    fun `a record goes to another project only after a yes`() {
        val choices = listOf(FormChoice("hill", "Wells and water", "3", "Hill villages"))
        recordScreen(RecordPage(refused, "wells", choices = choices)) {
            press("Hill villages")
            press(said(R.string.common_cancel))
            assertEquals(emptyList<String>(), done)
            press("Hill villages")
            press(said(R.string.collect_send_as_yes))
            press(said(R.string.collect_send_again))
        }
        assertEquals(listOf("as hill", "again"), done)
    }

    @Test
    fun `keys that are the same are accepted`() {
        keys(KeyQuestion.KEYS) { press(said(R.string.collect_compare_yes)) }
        assertEquals(listOf("accept"), done)
    }

    private fun keys(question: KeyQuestion, act: ComposeUiTest.() -> Unit) {
        val asked = if (question == KeyQuestion.OPENED) emptyList() else List(4) { "w2ft 9rka" }
        val page = KeysPage(SEALED, question, List(4) { "k7qd 2m4x" }, asked, canAccept = true)
        val actions = KeysActions(back = { done += "back" }, accept = { done += "accept" })
        onScreen({ KeysScreen(KeysState(Loaded.Here(page)), actions) }, act)
    }

    @Test
    fun `whoever finds that keys are different is told what to do, and is not invited to accept them`() {
        keys(KeyQuestion.KEYS) {
            press(said(R.string.collect_compare_no))
            onNode(hasText(said(R.string.collect_keys_different_text))).assertIsDisplayed()
            onNode(hasText(said(R.string.collect_compare_yes))).assertDoesNotExist()
            onNode(hasText(said(R.string.common_back)) and hasClickAction()).performClick()
        }
        assertEquals(listOf("back"), done)
    }

    @Test
    fun `whoever finds that nobody meant the server to read along is told what holds until then`() {
        keys(KeyQuestion.OPENED) {
            press(said(R.string.collect_keys_opened_no))
            onNode(hasText(said(R.string.android_keys_not_intended))).assertIsDisplayed()
            onNode(hasText(said(R.string.collect_keys_opened_yes))).assertDoesNotExist()
        }
        assertEquals(emptyList<String>(), done)
    }

    @Test
    fun `nobody is asked to accept that there are no keys`() {
        val page = KeysPage(SEALED, KeyQuestion.NONE_LEFT, listOf("k7qd 2m4x"))
        onScreen({ KeysScreen(KeysState(Loaded.Here(page)), KeysActions()) }) {
            onNode(hasText(said(R.string.collect_compare_yes))).assertDoesNotExist()
        }
    }

    @Test
    fun `a person is removed only after a yes, and never while something is unsent`() {
        var state by mutableStateOf(LeaveState("Reba", "Riverbend", drafts = 1, sent = 2, unsent = 1))
        val actions = LeaveActions(sendNow = { done += "send" }, leave = { done += "leave" })
        onScreen({ LeaveScreen(state, actions) }) {
            onNode(hasText(said(R.string.collect_leave_yes))).assertDoesNotExist()
            press(said(R.string.collect_send_now))
            // Nothing was counted, but the store knows better.
            state = state.copy(unsent = 0, problem = "unsent_records")
            onNode(hasText(said(R.string.collect_leave_yes))).assertDoesNotExist()
            press(said(R.string.collect_send_now))
            state = state.copy(problem = null)
            press(said(R.string.collect_leave_yes))
            press(said(R.string.common_cancel))
            assertEquals(listOf("send", "send"), done)
            press(said(R.string.collect_leave_yes))
            onNode(hasText(said(R.string.collect_leave_yes)) and hasClickAction() and inDialog).performClick()
        }
        assertEquals(listOf("send", "send", "leave"), done)
    }

    @Test
    fun `sending is offered to whoever leaves only where it helps`() {
        var state by mutableStateOf(LeaveState("Reba", "Riverbend", unsent = 2, attention = 1))
        val actions = LeaveActions(sendNow = { done += "send" }, toOutbox = { done += "outbox" })
        onScreen({ LeaveScreen(state, actions) }) {
            press(said(R.string.collect_send_now))
            onNode(hasText(said(R.string.collect_handed_in_back))).assertDoesNotExist()
            state = state.copy(unsent = 1)
            onNode(hasText(said(R.string.collect_send_now))).assertDoesNotExist()
            press(said(R.string.collect_handed_in_back))
        }
        assertEquals(listOf("send", "outbox"), done)
    }

    @Test
    fun `a list is searched once the person pauses`() {
        val page = ListPage("l1", "Schools", 900, List(3) { EntryItem("e$it", "School $it") }, more = true)
        val actions = ListActions({ gone += it }, search = { done += it }, more = { done += "more" })
        onScreen({ ListScreen(Loaded.Here(page), actions) }) {
            mainClock.autoAdvance = false
            onNode(hasSetTextAction()).performTextInput("h")
            waitForIdle()
            mainClock.advanceTimeBy(100)
            onNode(hasSetTextAction()).performTextInput("i")
            waitForIdle()
            mainClock.advanceTimeBy(100)
            // The empty field was told when the screen was opened.
            assertEquals(listOf(""), done)
            mainClock.advanceTimeBy(500)
            assertEquals(2, done.size)
            mainClock.autoAdvance = true
            press("School 2")
            press(said(R.string.collect_list_more))
        }
        assertEquals("more", done.last())
        assertEquals(listOf<WorkPlace>(WorkPlace.Entry("l1", "e2")), gone)
    }

    @Test
    fun `an entry of a list may have any word for its ID`() {
        val found = listOf("search", "more", "stale").map { EntryItem(it, "Called $it") }
        val page = ListPage("l1", "Schools", 900, found, more = true)
        val here = Loaded.Here(page, stale = "damaged")
        onScreen({ ListScreen(here, ListActions({ gone += it })) }) { for (entry in found) press(entry.label) }
        assertEquals(found.map { WorkPlace.Entry("l1", it.id) }, gone)
    }

    @Test
    fun `messages and lists open what was pressed`() {
        val messages = listOf(MessageItem("m1", "The ferry", "Dipu", NOW, unread = true))
        onScreen({ MessagesScreen(Loaded.Here(messages), PageActions({ gone += it })) }) { press("The ferry") }
        val lists = listOf(SharedList("l1", "Schools", 14))
        onScreen({ ListsScreen(Loaded.Here(lists), PageActions({ gone += it })) }) { press("Schools") }
        assertEquals(listOf(WorkPlace.Message("m1"), WorkPlace.SharedList("l1")), gone)
    }

    @Test
    fun `what could not be loaded can be tried again`() {
        onScreen({ MessagesScreen(Loaded.Failed("damaged"), PageActions(retry = { done += "retry" })) }) {
            press(said(R.string.common_try_again))
        }
        assertEquals(listOf("retry"), done)
    }

    @Test
    fun `nobody is asked to try again what is gone`() {
        onScreen({ MessagesScreen(Loaded.Failed("not_found"), PageActions()) }) {
            onNode(hasText(said(R.string.common_load_failed))).assertExists()
            onNode(hasText(said(R.string.common_try_again))).assertDoesNotExist()
        }
    }

    /** The answer may stand on the row as well, under the name of the setting. */
    private fun ComposeUiTest.choose(setting: String, answer: String) {
        press(setting)
        onNode(hasText(answer) and isSelectable()).performClick()
        waitForIdle()
    }

    @Test
    fun `settings report what was chosen, and only a change`() {
        val looks = mutableListOf<Appearance>()
        val actions = SettingsActions(
            go = { gone += it },
            language = { done += it.name },
            appearance = { looks += it },
            swipe = { done += "swipe $it" },
            wifiOnly = { done += "wifi $it" }
        )
        val state = SettingsState(Language.ENGLISH, usedBytes = 48_000_000)
        onScreen({ SettingsScreen(state, actions) }) {
            choose(said(R.string.common_language), said(Language.ENGLISH.ownName))
            choose(said(R.string.common_language), said(Language.BANGLA.ownName))
            choose(said(R.string.common_theme), said(R.string.common_theme_dark))
            choose(said(R.string.common_text_size), "130%")
            for (switch in listOf(R.string.collect_swipe, R.string.collect_wifi_only)) {
                scrollTo(hasText(said(switch)))
                onNode(isToggleable() and hasText(said(switch))).performClick()
            }
            press(said(R.string.collect_pin_change))
            press(said(R.string.android_phone_settings))
        }
        assertEquals(listOf("BANGLA", "swipe true", "wifi true"), done)
        assertEquals(listOf(Appearance(dark = true), Appearance(textPercent = 130)), looks)
        assertEquals(listOf(WorkPlace.ChangePin, WorkPlace.PhoneStorage), gone)
    }

    @Test
    fun `Bangla digits are the same PIN, and a wrong one is taken out of its field`() {
        var state by mutableStateOf(ChangePinState())
        val actions = ChangePinActions(change = { old, new, again -> done += "$old $new $again" })
        onScreen({ ChangePinScreen(state, actions) }) {
            val fields = onAllNodes(hasSetTextAction())
            fields[0].performTextInput("১২৩৭৮৯")
            fields[1].performTextInput("7a4 19২8")
            fields[2].performTextInput("741928")
            press(said(R.string.collect_pin_change))
            state = ChangePinState(fault = PinFault.OldWrong(triesLeft = 3))
            val wrong = said(R.string.collect_pin_wrong_left, "n" to 3)
            onNode(SemanticsMatcher.expectValue(SemanticsProperties.Error, wrong)).assertExists()
            press(said(R.string.collect_pin_change))
        }
        assertEquals(listOf("123789 741928 741928", " 741928 741928"), done)
    }

    @Test
    fun `about leads to the licences of others and to a new version`() {
        val state = AboutState("0.3.0", "Riverbend", "https://survey.example.org", "7f3a 91c4", "0198", NOW)
        onScreen({ AboutScreen(state, PageActions({ gone += it })) }) {
            press(said(R.string.collect_update_look))
            press(said(R.string.android_licences_others))
        }
        assertEquals(listOf(WorkPlace.NewVersion, WorkPlace.Licences), gone)
    }
}
