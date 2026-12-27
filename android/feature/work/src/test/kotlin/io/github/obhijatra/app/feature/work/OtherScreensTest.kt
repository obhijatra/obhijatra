// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import androidx.compose.material3.SnackbarDuration
import androidx.compose.material3.SnackbarHostState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.hasClickAction
import androidx.compose.ui.test.hasScrollToNodeAction
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.isDialog
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollToNode
import androidx.compose.ui.test.performTextInput
import io.github.obhijatra.app.core.designsystem.Appearance
import io.github.obhijatra.app.core.designsystem.testing.Look
import io.github.obhijatra.app.core.strings.Language
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** The screens below the four main ones, as pictures. */
@OptIn(ExperimentalTestApi::class)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36])
class OtherScreensTest {
    private val back = PageActions()
    private val old = listOf("k7qd 2m4x p3ab 6wzt n5hc")
    private val new = listOf("k7qd 2m4x p3ab 6wzt n5hc", "w2ft 9rka m4vd 3xqs h7pb")

    private fun keys(name: String, page: KeysPage, looks: List<Look> = FEW, problem: String? = null) =
        picture(name, looks) { KeysScreen(KeysState(Loaded.Here(page), problem = problem), KeysActions()) }

    @Test
    fun keysBeforeTheFirstRecord() = keys(
        "keys-first",
        KeysPage(SEALED, KeyQuestion.FIRST, asked = new, canAccept = true),
        Look.All
    )

    @Test
    fun keysChanged() = keys("keys-changed", KeysPage(SEALED, KeyQuestion.KEYS, old, new, canAccept = true))

    @Test
    fun keysOpened() = keys(
        "keys-opened",
        KeysPage(SEALED, KeyQuestion.OPENED, old, canAccept = true),
        problem = "unexpected"
    )

    @Test
    fun keysGone() = keys("keys-none-left", KeysPage(SEALED, KeyQuestion.NONE_LEFT, old))

    @Test
    fun keysInUse() = keys("keys-used", KeysPage(SEALED, KeyQuestion.NONE, old))

    @Test
    fun keysAreDifferent() = picture(
        "keys-different",
        before = { onNode(hasText("They are different") or hasText("মেলেনি")).performClick() }
    ) { KeysScreen(KeysState(Loaded.Here(KeysPage(SEALED, KeyQuestion.KEYS, old, new, true))), KeysActions()) }

    @Test
    fun nobodyMeantToOpenIt() = picture(
        "keys-not-intended",
        before = { onNode(hasText("It is not") or hasText("তা নয়")).performClick() }
    ) { KeysScreen(KeysState(Loaded.Here(KeysPage(SEALED, KeyQuestion.OPENED, old, canAccept = true))), KeysActions()) }

    @Test
    fun messages() = picture("messages", Look.All) {
        MessagesScreen(
            Loaded.Here(
                listOf(
                    MessageItem(
                        "m1",
                        say("Bring the depth gauge tomorrow", "কাল গভীরতা মাপার যন্ত্র আনবেন"),
                        say("Dipu", "দীপু"),
                        NOW - 3 * HOUR,
                        unread = true
                    ),
                    MessageItem(
                        "m2",
                        say("The ferry does not run on Sunday", "রবিবার ফেরি চলবে না"),
                        say("Dipu", "দীপু"),
                        NOW - 2 * DAY
                    )
                )
            ),
            back
        )
    }

    @Test
    fun noMessages() = picture("messages-none") { MessagesScreen(Loaded.Here(emptyList()), back) }

    @Test
    fun message() = picture("message") {
        val message = MessageItem(
            "m1",
            say("Bring the depth gauge tomorrow", "কাল গভীরতা মাপার যন্ত্র আনবেন"),
            say("Dipu", "দীপু"),
            NOW - 3 * HOUR,
            body = say(
                "We measure the four wells by the ferry once more.\n\nMeet at nine at the landing.",
                "ফেরিঘাটের চারটি নলকূপ আবার মাপা হবে।\n\nসকাল নয়টায় ঘাটে দেখা হবে।"
            )
        )
        MessageScreen(Loaded.Here(message), back)
    }

    @Test
    fun lists() = picture("lists") {
        val all = listOf(
            SharedList("l1", say("Households of the river villages", "নদীর গ্রামের খানা"), 1_284),
            SharedList("l2", say("Schools", "স্কুল"), 1)
        )
        ListsScreen(Loaded.Here(all), back)
    }

    @Test
    fun noLists() = picture("lists-none") { ListsScreen(Loaded.Here(emptyList()), back) }

    @Test
    fun list() = picture("list", Look.All) {
        val found = (101..112).map { EntryItem("$it", say("House $it, Kajol", "বাড়ি $it, কাজল")) }
        val title = say("Households of the river villages", "নদীর গ্রামের খানা")
        ListScreen(Loaded.Here(ListPage("l1", title, 1_284, found, more = true)), ListActions())
    }

    @Test
    fun nothingFound() = picture(
        "list-none",
        before = { onNode(hasSetTextAction()).performTextInput("market") }
    ) {
        val title = say("Schools", "স্কুল")
        ListScreen(Loaded.Here(ListPage("l2", title, 14, emptyList())), ListActions())
    }

    @Test
    fun entry() = picture("entry") {
        val facts = listOf("label" to say("House 101", "বাড়ি ১০১"), "ward" to "4", "people" to "6", "remark" to "")
        EntryScreen(Loaded.Here(EntryPage(say("House 101", "বাড়ি ১০১"), facts, changedHere = true)), back)
    }

    private val settings = SettingsState(
        Language.ENGLISH,
        lockAfterMinutes = 15,
        usedBytes = 48_000_000,
        freeBytes = 3_100_000_000
    )

    @Test
    fun settings() = picture("settings", Look.All) { SettingsScreen(settingsHere(), SettingsActions()) }

    @Composable
    private fun settingsHere() =
        settings.copy(language = if (say("en", "bn") == "bn") Language.BANGLA else Language.ENGLISH)

    @Test
    fun settingsEnd() = picture(
        "settings-end",
        before = {
            onNode(hasScrollToNodeAction()).performScrollToNode(
                hasText("Open the device settings") or hasText("ডিভাইসের সেটিংস খুলুন")
            )
        }
    ) { SettingsScreen(settingsHere().copy(wifiOnly = true, wifiForced = true, swipe = true), SettingsActions()) }

    private fun choosing(name: String, english: String, bangla: String) = picture(
        name,
        before = {
            val row = (hasText(english) or hasText(bangla)) and hasClickAction()
            onNode(hasScrollToNodeAction()).performScrollToNode(row)
            onNode(row).performClick()
        }
    ) { SettingsScreen(settingsHere().copy(appearance = Appearance(textPercent = 115)), SettingsActions()) }

    @Test
    fun choosingTheLanguage() = choosing("settings-language", "Language", "ভাষা")

    @Test
    fun choosingTheColours() = choosing("settings-colours", "Colours", "রং")

    @Test
    fun choosingTheTextSize() = choosing("settings-text-size", "Text size", "লেখার আকার")

    @Test
    fun pinChanged() = picture("settings-pin-changed") {
        val snackbars = remember { SnackbarHostState() }
        val text = say("PIN changed", "পিন বদলানো হয়েছে")
        LaunchedEffect(Unit) { snackbars.showSnackbar(text, duration = SnackbarDuration.Indefinite) }
        CompositionLocalProvider(LocalSnackbars provides snackbars) {
            SettingsScreen(settingsHere(), SettingsActions())
        }
    }

    @Test
    fun settingNotKept() = picture("settings-failed") {
        SettingsScreen(settingsHere().copy(problem = "storage_full"), SettingsActions())
    }

    @Test
    fun changingThePin() = picture("pin", Look.All) { ChangePinScreen(ChangePinState(), ChangePinActions()) }

    @Test
    fun wrongOldPin() = picture("pin-wrong") {
        ChangePinScreen(ChangePinState(fault = PinFault.OldWrong(3)), ChangePinActions())
    }

    @Test
    fun pinTooSimple() = picture("pin-simple") {
        ChangePinScreen(ChangePinState(least = 8, fault = PinFault.TooSimple), ChangePinActions())
    }

    @Test
    fun pinNotStored() = picture("pin-failed") {
        ChangePinScreen(ChangePinState(fault = PinFault.Other("storage_full")), ChangePinActions())
    }

    @Test
    fun about() = picture("about", Look.All, { "https://" in it || "0198" in it }) { AboutScreen(aboutHere(), back) }

    @Test
    fun aboutEnd() = picture(
        "about-end",
        mayBreak = { "https://" in it || "0198" in it },
        before = {
            onNode(hasScrollToNodeAction()).performScrollToNode(hasText("Work of others") or hasText("অন্যদের কাজ"))
        }
    ) { AboutScreen(aboutHere(), back) }

    @Composable
    private fun aboutHere() = AboutState(
        "0.3.0",
        site(),
        "https://survey.example.org",
        "7f3a91c4be20d5e8",
        "0198f2c4-7a31-7c55-9d0e-3b6a1f24c870",
        NOW - 12 * MINUTE
    )

    @Test
    fun licences() = picture("licences") {
        val text = listOf(
            Paragraph("Invented library 1.2", heading = true),
            Paragraph("Made by nobody at all in 2026"),
            Paragraph("Permission is granted to anybody to try this out."),
            Paragraph("Another one 3.0", heading = true),
            Paragraph("The same as above.")
        )
        LicencesScreen(Loaded.Here(text), back)
    }

    @Test
    fun licencesNotRead() = picture("licences-failed") { LicencesScreen(Loaded.Failed("unexpected"), back) }

    @Test
    fun leaving() = picture("leave", Look.All) {
        LeaveScreen(LeaveState(person(), site(), drafts = 2, sent = 14), LeaveActions())
    }

    @Test
    fun leavingWithUnsentRecords() = picture("leave-unsent") {
        LeaveScreen(LeaveState(person(), site(), sent = 14, unsent = 3), LeaveActions())
    }

    @Test
    fun leavingWithRefusedRecords() {
        picture("leave-attention") {
            LeaveScreen(LeaveState(person(), site(), sent = 14, unsent = 1, attention = 1), LeaveActions())
        }
        picture("leave-attention-more") {
            LeaveScreen(LeaveState(person(), site(), sent = 14, unsent = 3, attention = 2), LeaveActions())
        }
    }

    @Test
    fun leavingBeforeItIsCounted() = picture("leave-soon") {
        LeaveScreen(LeaveState(person(), site(), drafts = null, sent = null), LeaveActions())
    }

    @Test
    fun leavingRefused() = picture("leave-refused") {
        LeaveScreen(LeaveState(person(), site(), problem = "unsent_records"), LeaveActions())
    }

    @Test
    fun leavingForSure() = picture(
        "leave-ask",
        before = {
            val leave = hasText("Remove from this device") or hasText("এই ডিভাইস থেকে সরান")
            onNode(leave and hasClickAction()).performClick()
            onNode(isDialog()).assertExists()
        }
    ) { LeaveScreen(LeaveState(person(), site(), drafts = 2, sent = 14), LeaveActions()) }
}
