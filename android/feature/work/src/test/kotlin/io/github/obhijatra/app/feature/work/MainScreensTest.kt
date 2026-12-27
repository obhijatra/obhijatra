// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.hasScrollToNodeAction
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.onFirst
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollToNode
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.test.swipeUp
import io.github.obhijatra.app.core.designsystem.testing.Look
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** The four main screens in every state, as pictures. */
@OptIn(ExperimentalTestApi::class)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36])
class MainScreensTest {
    private val none = FrameActions()

    @Test
    fun forms() = picture("forms", Look.All) {
        FormsScreen(home(), frame(WAITING.copy(connection = Connection.GOOD), unread = 1), none)
    }

    @Test
    fun formsWithNothingElse() = picture("forms-calm") {
        FormsScreen(home(page = page().copy(drafts = emptyList(), corrections = emptyList())), frame(), none)
    }

    @Test
    fun formsScrolled() = picture(
        "forms-scrolled",
        before = {
            onAllNodes(hasScrollToNodeAction()).onFirst().performTouchInput { swipeUp() }
        }
    ) { FormsScreen(home(page = page().copy(corrections = corrections())), frame(), none) }

    @Test
    fun formsOfManyKinds() = picture("forms-states") {
        val forms = listOf(
            form("1", WELLS, ready = false, missing = 2_400_000),
            form("2", VISITS, missing = 40_000),
            form("3", HOUSES, open = false),
            form("4", SEALED, endToEnd = true),
            form("5", SEALED, endToEnd = true, keys = KeyQuestion.FIRST),
            form("6", SEALED, endToEnd = true, keys = KeyQuestion.NONE_LEFT)
        )
        FormsScreen(home(page = FormsPage(forms = forms, projects = projects())), frame(), none)
    }

    @Test
    fun formsWaitForWifi() = picture("forms-held") {
        val forms = listOf(
            form("1", WELLS, ready = false, missing = 3_400_000, lacksLargeFile = true),
            form("2", VISITS, missing = 2_400_000, lacksLargeFile = true),
            form("3", HOUSES)
        )
        val sending = Sending(Connection.GOOD, lastSync = NOW, formsComing = true, formsHeld = true)
        FormsScreen(home(page = FormsPage(forms = forms, projects = projects())), frame(sending), none)
    }

    @Test
    fun formsWithSearch() = picture("forms-search") {
        val forms = (1..9).map { form("$it", listOf(WELLS, VISITS, HOUSES)[it % 3], version = "$it") }
        FormsScreen(home(page = FormsPage(forms = forms, projects = projects())), frame(), none)
    }

    @Test
    fun noFormsYet() = picture("forms-none") { FormsScreen(home(page = FormsPage()), frame(), none) }

    @Test
    fun formsAreFetched() = picture("forms-first") {
        FormsScreen(
            home(page = FormsPage(told = false)),
            frame(Sending(Connection.CHECKING), SendNow(busy = true)),
            none
        )
    }

    @Test
    fun formsNotFetchedWithoutAConnection() = picture("forms-first-offline") {
        FormsScreen(home(page = FormsPage(told = false)), frame(Sending(Connection.OFFLINE)), none)
    }

    @Test
    fun formsNotRead() = picture("forms-failed") {
        FormsScreen(FormsState(person(), page = Loaded.Failed("damaged")), frame(), none)
    }

    @Test
    fun formsNotReadAgain() = picture("forms-stale") {
        FormsScreen(FormsState(person(), page = Loaded.Here(page(), stale = "damaged")), frame(), none)
    }

    @Test
    fun allDrafts() = picture("drafts", Look.All) {
        DraftsScreen(DraftsState(Loaded.Here(drafts())), frame(WAITING), none, DraftsActions())
    }

    @Test
    fun noDrafts() = picture("drafts-none") {
        DraftsScreen(DraftsState(Loaded.Here(emptyList())), frame(), none, DraftsActions())
    }

    @Test
    fun deletingADraft() = picture(
        "drafts-delete",
        before = {
            val delete = hasContentDescription("Delete the draft", substring = true) or
                hasContentDescription("মুছুন", substring = true)
            onNode(hasScrollToNodeAction()).performScrollToNode(delete)
            onAllNodes(delete).onFirst().performClick()
        }
    ) {
        DraftsScreen(DraftsState(Loaded.Here(drafts()), "storage_full"), frame(), none, DraftsActions())
    }

    @Test
    fun manyDraftsToSearch() = picture("drafts-many", Look.All) {
        DraftsScreen(DraftsState(Loaded.Here(manyDrafts())), frame(), none, DraftsActions())
    }

    @Test
    fun orderingDrafts() = picture(
        "drafts-order",
        before = {
            val order = hasText("Last changed") or hasText("শেষ বদলানো")
            onNode(hasScrollToNodeAction()).performScrollToNode(order)
            onNode(order).performClick()
        }
    ) { DraftsScreen(DraftsState(Loaded.Here(manyDrafts())), frame(), none, DraftsActions()) }

    @Test
    fun searchingRecords() = picture(
        "outbox-search",
        before = { onNode(hasSetTextAction()).performTextInput("zz") }
    ) {
        val many = records() + record("i", Stage.SENT, say("Ferry landing", "ফেরিঘাট"))
        OutboxScreen(Loaded.Here(OutboxPage(all = many.size)), frame(), none)
    }

    @Test
    fun outboxThatWaitsForWifi() = picture("outbox-wifi") {
        val waiting = records().filter { it.stage == Stage.WAITING }.map { it.copy(onTheWay = false) }
        val sending = Sending(Connection.GOOD, unsent = 2, lastSync = NOW - MINUTE, filesHeld = true)
        OutboxScreen(Loaded.Here(outbox(waiting)), frame(sending), none)
    }

    @Test
    fun outbox() = picture("outbox", Look.All) {
        val sending = Sending(Connection.FAIR, true, 1, unsent = 3, attention = 1, lastSync = NOW - MINUTE)
        OutboxScreen(Loaded.Here(outbox(records())), frame(sending), none)
    }

    @Test
    fun outboxWhileOffline() = picture("outbox-offline") {
        val waiting = records().filter { it.stage == Stage.WAITING }.map { it.copy(onTheWay = false) }
        OutboxScreen(Loaded.Here(outbox(waiting, unseen = 2)), frame(WAITING.copy(unsent = 2)), none)
    }

    @Test
    fun outboxWithAllSent() = picture("outbox-sent") {
        OutboxScreen(Loaded.Here(outbox(records().filter { it.stage == Stage.SENT })), frame(), none)
    }

    @Test
    fun emptyOutbox() = picture("outbox-none") { OutboxScreen(Loaded.Here(OutboxPage()), frame(), none) }

    @Test
    fun more() = picture("more", Look.All) {
        MoreScreen(MoreState(person(), site(), lists = true, earlier = true, others = true), frame(unread = 2), none)
    }

    @Test
    fun moreForOnePerson() = picture("more-few") { MoreScreen(MoreState(person(), site()), frame(), none) }

    @Test
    fun loading() = picture("loading", before = { mainClock.advanceTimeBy(400) }) {
        OutboxScreen(Loaded.Soon, frame(), none)
    }
}
