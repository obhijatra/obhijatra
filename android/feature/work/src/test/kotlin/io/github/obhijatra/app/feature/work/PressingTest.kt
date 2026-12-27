// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.semantics.getOrNull
import androidx.compose.ui.test.ComposeUiTest
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.assert
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.hasAnyAncestor
import androidx.compose.ui.test.hasClickAction
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.isDialog
import androidx.compose.ui.test.isToggleable
import androidx.compose.ui.test.onFirst
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.performTextReplacement
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.errorWords
import org.junit.Assert.assertEquals
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

/** What pressing something on the four main screens does, and what it does not do without asking. */
@OptIn(ExperimentalTestApi::class)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36])
class PressingTest {
    private val gone = mutableListOf<WorkPlace>()
    private val sent = mutableListOf<Boolean>()
    private var locked = 0
    private val actions = FrameActions({ gone += it }, { locked++ }, { sent += it })

    private fun forms(
        frame: Frame = frame(),
        warnings: Warnings = Warnings(),
        given: @Composable () -> FormsPage = { page() },
        act: ComposeUiTest.() -> Unit
    ) = onScreen({ FormsScreen(home(warnings, given()), frame, actions) }, act)

    @Test
    fun `a form begins a record, and one with new keys shows them first`() {
        val sealed = form("sealed", SEALED, endToEnd = true, keys = KeyQuestion.FIRST)
        forms(given = { FormsPage(forms = FORMS + sealed) }) {
            press("Wells and water")
            press("Women’s health")
        }
        assertEquals(listOf(WorkPlace.NewRecord("wells"), WorkPlace.Keys("sealed")), gone)
    }

    @Test
    fun `a form that is closing or not here yet cannot be pressed`() {
        val forms = listOf(form("a", WELLS, open = false), form("b", VISITS, ready = false, missing = 9))
        forms(given = { FormsPage(forms = forms) }) {
            for (name in listOf("Wells and water", "School visit")) {
                onNode(hasText(name)).assertIsDisplayed()
                onNode(hasText(name) and hasClickAction()).assertDoesNotExist()
            }
        }
    }

    @Test
    fun `forms are said to be on their way only while there is a connection`() {
        val none: @Composable () -> FormsPage = { FormsPage(told = false) }
        forms(frame(Sending(Connection.GOOD)), given = none) {
            onNode(hasText(said(R.string.collect_first_heading))).assertIsDisplayed()
        }
        forms(frame(Sending(Connection.OFFLINE)), given = none) {
            onNode(hasText(said(R.string.collect_first_heading))).assertDoesNotExist()
            onNode(hasText(said(R.string.android_first_waiting))).assertIsDisplayed()
        }
    }

    @Test
    fun `an app that is too old begins no records, and does not look as if it did`() {
        forms(warnings = Warnings(appTooOld = true)) {
            scrollTo(hasText("Wells and water"))
            onNode(hasText("Wells and water") and hasClickAction()).assertDoesNotExist()
            // What was begun goes on.
            press("Asim’s household")
        }
        assertEquals(listOf<WorkPlace>(WorkPlace.Draft("d1")), gone)
    }

    @Test
    fun `corrections and drafts are a press away`() {
        forms(given = { FormsPage(forms = FORMS, drafts = drafts(), corrections = corrections()) }) {
            press("Kajol’s household")
            onNode(hasText("Tultul’s household")).assertDoesNotExist()
            press(said(R.string.collect_records_more, "n" to 1))
            press("Tultul’s household")
            press("Asim’s household")
            press(said(R.string.collect_all_drafts, "n" to 3))
        }
        assertEquals(
            listOf(WorkPlace.Record("r1"), WorkPlace.Record("r3"), WorkPlace.Draft("d1"), WorkPlace.Main.DRAFTS),
            gone
        )
    }

    @Test
    fun `many forms can be searched by name`() {
        val many = List(9) { form("f$it", FormName("Survey $it")) }
        forms(given = { FormsPage(forms = many) }) {
            onNode(hasSetTextAction()).performTextInput("vey 7")
            onNode(hasText("Survey 7")).assertExists()
            onNode(hasText("Survey 1")).assertDoesNotExist()
            onNode(hasSetTextAction()).performTextInput("zz")
            onNode(hasText(said(R.string.collect_forms_none_found))).assertIsDisplayed()
        }
    }

    @Test
    fun `the lock and the places at the foot`() {
        forms {
            onNode(hasContentDescription(said(R.string.collect_lock_now))).performClick()
            for (place in listOf(R.string.collect_drafts, R.string.collect_outbox, R.string.collect_more)) {
                onAllNodes(hasText(said(place)) and hasClickAction()).fetchSemanticsNodes().also {
                    assertEquals(said(place), 1, it.size)
                }
                press(said(place))
            }
        }
        assertEquals(1, locked)
        assertEquals(listOf(WorkPlace.Main.DRAFTS, WorkPlace.Main.OUTBOX, WorkPlace.Main.MORE), gone)
    }

    @Test
    fun `notices lead somewhere, can be put away, and the rest is shown when asked for`() {
        val warnings = Warnings(clockWrong = true, appTooOld = true, leastDigits = 8, leftover = true)
        forms(warnings = warnings) {
            press(said(R.string.android_phone_settings))
            onNode(hasText(said(R.string.collect_pin_short))).assertDoesNotExist()
            press(said(R.string.collect_notices_more, "n" to 2))
            press(said(R.string.collect_pin_change))
            scrollTo(hasText(said(R.string.collect_leftover)))
            onNode(hasContentDescription(said(R.string.common_dismiss))).performClick()
            onNode(hasText(said(R.string.collect_leftover))).assertDoesNotExist()
        }
        assertEquals(listOf(WorkPlace.PhoneClock, WorkPlace.ChangePin), gone)
    }

    @Test
    fun `large files go over mobile data only when the person says so`() {
        val waiting = frame(Sending(Connection.GOOD, unsent = 2, lastSync = NOW, filesHeld = true))
        val inSheet = hasAnyAncestor(isDialog())
        onScreen({ DraftsScreen(DraftsState(), waiting, actions, DraftsActions()) }) {
            press(said(R.string.collect_line_waiting, "n" to 2))
            val send = hasText(said(R.string.collect_send_now)) and hasClickAction() and inSheet
            onNode(send).performClick()
            onNode(isToggleable() and inSheet).performClick()
            onNode(send).performClick()
        }
        assertEquals(listOf(false, true), sent)
    }

    @Test
    fun `a draft is deleted only after a yes`() {
        val deleted = mutableListOf<String>()
        onScreen({
            DraftsScreen(DraftsState(Loaded.Here(drafts())), frame(), actions, DraftsActions({ deleted += it }))
        }) {
            val bin = hasContentDescription(said(R.string.collect_draft_delete_what, "title" to "Asim’s household"))
            onNode(bin).performClick()
            press(said(R.string.common_cancel))
            assertEquals(emptyList<String>(), deleted)
            onNode(bin).performClick()
            press(said(R.string.collect_draft_delete))
            onNode(isDialog()).assertDoesNotExist()
            press("Hilltop primary school")
        }
        assertEquals(listOf("d1"), deleted)
        assertEquals(listOf<WorkPlace>(WorkPlace.Draft("d2")), gone)
    }

    @Test
    fun `the outbox opens a record and shows more when asked for`() {
        val records = List(40) { record("a", Stage.SENT, "House ${it + 1}").copy(id = "$it", sentAt = NOW - it) }
        onScreen({ OutboxScreen(Loaded.Here(outbox(records)), frame(), actions) }) {
            press("House 1")
            press(said(R.string.collect_records_more, "n" to 10))
            press("House 40")
        }
        assertEquals(listOf(WorkPlace.Record("0"), WorkPlace.Record("39")), gone)
    }

    private val oneWaits = outbox(listOf(record("c", Stage.WAITING, "Well")))

    @Test
    fun `the outbox sends at once`() {
        val here = frame(Sending(Connection.GOOD, unsent = 1, lastSync = NOW))
        onScreen({ OutboxScreen(Loaded.Here(oneWaits), here, actions) }) { press(said(R.string.collect_send_now)) }
        assertEquals(listOf(false), sent)
    }

    @Test
    fun `the outbox asks about mobile data where large files would only go on waiting for Wi-Fi`() {
        val here = frame(Sending(Connection.GOOD, unsent = 1, lastSync = NOW, filesHeld = true))
        val inSheet = hasAnyAncestor(isDialog())
        onScreen({ OutboxScreen(Loaded.Here(oneWaits), here, actions) }) {
            press(said(R.string.collect_send_now))
            assertEquals(emptyList<Boolean>(), sent)
            onNode(isToggleable() and inSheet).performClick()
            onNode(hasText(said(R.string.collect_send_now)) and hasClickAction() and inSheet).performClick()
        }
        assertEquals(listOf(true), sent)
    }

    @Test
    fun `what came of sending takes the place of why something waits`() {
        val why = said(R.string.collect_why_soon)
        val unreachable = RuntimeEnvironment.getApplication().errorWords("no_connection")
        var here by mutableStateOf(frame(Sending(Connection.GOOD, unsent = 1, lastSync = NOW)))
        onScreen({ SyncSheet(here, actions.sendNow, onDismiss = {}) }) {
            onNode(hasText(why)).assertExists()
            here = here.copy(sendNow = SendNow(finished = true, error = "no_connection"))
            waitForIdle()
            onNode(hasText(why)).assertDoesNotExist()
            onNode(hasText(unreachable)).assertExists()
            // Everything has gone: nothing is offered to be sent, but the office may have something new.
            here = frame(sendNow = SendNow(finished = true))
            waitForIdle()
            onNode(hasText(said(R.string.collect_send_now))).assertDoesNotExist()
            press(said(R.string.android_sync_look))
        }
        assertEquals(listOf(false), sent)
    }

    @Test
    fun `a button that is at work cannot be pressed again`() {
        val here = frame(Sending(Connection.GOOD, unsent = 1), SendNow(busy = true))
        onScreen({ OutboxScreen(Loaded.Here(oneWaits), here, actions) }) {
            press(said(R.string.collect_send_now))
        }
        assertEquals(emptyList<Boolean>(), sent)
    }

    @Test
    fun `many records are found by their own name or that of their form`() {
        val records = List(9) { record("a", Stage.SENT, "House ${it + 1}").copy(id = "$it") } +
            record("x", Stage.WAITING, "Hilltop", form = VISITS)
        var typed by mutableStateOf("")
        onScreen({
            val found = records.filter { matches(it.title.orEmpty(), it.form, typed, "en") }
            OutboxScreen(Loaded.Here(outbox(found).copy(all = records.size)), frame(), actions, { typed = it })
        }) {
            fun search(text: String) {
                onNode(hasSetTextAction()).performTextReplacement(text)
                waitForIdle()
                mainClock.advanceTimeBy(300)
                waitForIdle()
            }
            search("house 7")
            onNode(hasText("House 7")).assertExists()
            onNode(hasText("House 1")).assertDoesNotExist()
            search("SCHOOL")
            press("Hilltop")
            search("nobody")
            onNode(hasText(said(R.string.collect_records_none_found))).assertIsDisplayed()
        }
        assertEquals(listOf<WorkPlace>(WorkPlace.Record("x")), gone)
    }

    @Test
    fun `a few records need no search`() {
        onScreen({ OutboxScreen(Loaded.Here(outbox(records())), frame(), actions) }) {
            onNode(hasSetTextAction()).assertDoesNotExist()
        }
        onScreen({ DraftsScreen(DraftsState(Loaded.Here(drafts())), frame(), actions, DraftsActions()) }) {
            onNode(hasSetTextAction()).assertDoesNotExist()
        }
    }

    @Test
    fun `many drafts can be searched, and stand in the order of time or of their names`() {
        val drafts = listOf("Pond", "bridge", "Well", "Ferry", "Mill", "School", "Market", "Landing", "Orchard")
            .mapIndexed { i, title -> DraftItem(title, title, HOUSES, NOW - i * HOUR) }
        onScreen({ DraftsScreen(DraftsState(Loaded.Here(drafts.shuffled())), frame(), actions, DraftsActions()) }) {
            val isDraft = SemanticsMatcher("a draft") { node ->
                node.config.getOrNull(SemanticsProperties.Text)?.any { it.text in drafts.map { d -> d.title } } == true
            }

            fun first() = onAllNodes(isDraft and hasClickAction()).onFirst()
            first().assert(hasText("Pond"))
            press(said(R.string.collect_order_changed))
            onNode(hasText(said(R.string.collect_order_name)) and hasAnyAncestor(isDialog())).performClick()
            waitForIdle()
            first().assert(hasText("bridge"))
            onNode(hasSetTextAction()).performTextInput("el")
            first().performClick()
            onNode(hasSetTextAction()).performTextReplacement("nobody")
            onNode(hasText(said(R.string.collect_records_none_found))).assertIsDisplayed()
        }
        assertEquals(listOf<WorkPlace>(WorkPlace.Draft("Well")), gone)
    }

    @Test
    fun `more leads to everything else, and lists only where there are any`() {
        val state = mutableStateOf(MoreState("Reba", "Riverbend Survey Office", lists = true, earlier = true))
        var shown by state
        onScreen({ MoreScreen(shown, frame(), actions) }) {
            val lines = listOf(
                R.string.collect_messages,
                R.string.collect_lists,
                R.string.collect_earlier,
                R.string.collect_settings,
                R.string.collect_about,
                R.string.collect_add_person,
                R.string.collect_leave
            )
            for (line in lines) press(said(line))
            press(said(R.string.collect_lock_note))
            shown = MoreState("Reba", "Riverbend Survey Office")
            scrollTo(hasText(said(R.string.collect_messages)))
            onNode(hasText(said(R.string.collect_lists))).assertDoesNotExist()
            onNode(hasText(said(R.string.collect_earlier))).assertDoesNotExist()
        }
        assertEquals(
            listOf(
                WorkPlace.Messages,
                WorkPlace.Lists,
                WorkPlace.Earlier,
                WorkPlace.Settings,
                WorkPlace.About,
                WorkPlace.Join,
                WorkPlace.Leave
            ),
            gone
        )
        assertEquals(1, locked)
    }
}
