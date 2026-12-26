// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import androidx.compose.ui.test.ComposeUiTest
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.hasClickAction
import androidx.compose.ui.test.hasScrollToNodeAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollToNode
import io.github.obhijatra.app.core.designsystem.testing.Look
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** How sending goes, and what the person should know before they go on, as pictures. */
@OptIn(ExperimentalTestApi::class)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36])
class SyncAndNoticesTest {
    private val none = FrameActions()

    /** A sheet over the list of drafts, opened as people open it. */
    private fun sheet(name: String, frame: Frame, looks: List<Look> = FEW, before: ComposeUiTest.() -> Unit = {}) {
        val line = listOf("sent", "wait", "attention", "পাঠানো", "নিরাপদে", "নজর", "server", "সার্ভার")
            .map { hasText(it, substring = true) }
            .reduce { a, b -> a or b }
        val open: ComposeUiTest.() -> Unit = {
            onNode(line and hasClickAction() and !hasText("Outbox")).performClick()
            before()
        }
        picture(name, looks, before = open) {
            OutboxScreen(Loaded.Here(OutboxPage()), frame, none)
        }
    }

    @Test
    fun allSent() = sheet("sync-sent", frame())

    @Test
    fun waitingForWifi() = sheet(
        "sync-waiting",
        frame(WAITING.copy(connection = Connection.GOOD, filesHeld = true)),
        Look.All
    )

    @Test
    fun waitingForTheWord() = sheet("sync-by-hand", frame(WAITING.copy(connection = Connection.GOOD, byHand = true)))

    @Test
    fun needsAttention() = sheet(
        "sync-attention",
        frame(WAITING.copy(attention = 1, connection = Connection.GOOD, nextTry = NOW + 7 * MINUTE))
    )

    @Test
    fun didNotWork() = sheet(
        "sync-failed",
        frame(WAITING, SendNow(finished = true, error = "no_connection"))
    )

    @Test
    fun worked() = sheet("sync-done", frame(sendNow = SendNow(finished = true)))

    @Test
    fun neverReached() = sheet("sync-never", frame(Sending(Connection.CHECKING), SendNow(busy = true)))

    private fun notices(name: String, warnings: Warnings, sending: Sending = frame().sending) = picture(name) {
        FormsScreen(home(warnings, FormsPage(forms = FORMS, projects = projects())), frame(sending), none)
    }

    @Test
    fun cutOff() {
        notices("notice-revoked", Warnings(refused = "device_revoked"))
        notices("notice-unknown", Warnings(refused = "unknown_device"), WAITING)
        notices("notice-switched-off", Warnings(refused = "account_disabled"))
    }

    @Test
    fun serverMoved() {
        picture("notice-moved", mayBreak = { "https://" in it }) {
            val warnings = Warnings(movedTo = "https://survey.example.org")
            FormsScreen(home(warnings, FormsPage(forms = FORMS)), frame(WAITING), none)
        }
        picture("notice-moved-ready", mayBreak = { "https://" in it }) {
            val warnings = Warnings(movedTo = "https://survey.example.org")
            FormsScreen(home(warnings, FormsPage(forms = FORMS)), frame(), none)
        }
    }

    @Test
    fun clockAndVersion() = notices("notice-clock-update", Warnings(clockWrong = true, appTooOld = true))

    @Test
    fun keysAndPin() = notices("notice-keys-pin", Warnings(keysChanged = "wells", leastDigits = 8))

    @Test
    fun offlineAndRoom() = notices(
        "notice-offline-room",
        Warnings(mostDaysOffline = 30, freeBytes = 84_000_000),
        Sending(Connection.OFFLINE, lastSync = NOW - 26 * DAY)
    )

    @Test
    fun fromBefore() = notices("notice-earlier", Warnings(earlier = true, leftover = true))

    @Test
    fun moreThanTwo() = picture(
        "notices-all",
        before = {
            val more = hasText("Show 3 more notices") or hasText("আরও", substring = true)
            onNode(hasScrollToNodeAction()).performScrollToNode(more and hasClickAction())
        }
    ) {
        val warnings = Warnings(
            refused = "device_revoked",
            clockWrong = true,
            appTooOld = true,
            leastDigits = 8,
            freeBytes = 84_000_000
        )
        FormsScreen(home(warnings, FormsPage(forms = FORMS)), frame(), none)
    }
}
