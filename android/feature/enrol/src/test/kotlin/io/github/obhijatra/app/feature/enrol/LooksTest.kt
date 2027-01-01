// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.test.ComposeUiTest
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.SemanticsNodeInteraction
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.unit.dp
import androidx.test.core.app.ApplicationProvider
import io.github.obhijatra.app.core.designsystem.RecordState
import io.github.obhijatra.app.core.designsystem.testing.Look
import io.github.obhijatra.app.core.designsystem.testing.showIn
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/**
 * Shows every state of every screen in every look and checks it for everyone. The pictures are in
 * build/outputs/roborazzi/: look at them after a change.
 */
@OptIn(ExperimentalTestApi::class)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36])
class LooksTest {
    private fun show(
        name: String,
        before: ComposeUiTest.(Samples) -> Unit = {},
        looks: List<Look> = Look.All,
        content: @Composable (Samples) -> Unit
    ) {
        for (look in looks) {
            val samples = Samples.of(look)
            // Addresses and fingerprints have no places to break.
            showIn(look, name, { samples.address in it }, { before(samples) }) { content(samples) }
        }
    }

    private fun ComposeUiTest.press(id: Int) {
        val words = ApplicationProvider.getApplicationContext<android.content.Context>().words(id)
        val node: SemanticsNodeInteraction = onNode(hasText(words) or hasContentDescription(words))
        runCatching { node.performScrollTo() }
        node.performClick()
    }

    // ---- Language ----

    @Test
    fun language() = show("language") { LanguageScreen {} }

    // ---- Joining ----

    private fun join(name: String, state: JoinState) = show(name) { JoinScreen(state, recording()) }

    @Test
    fun join() = join("join", JoinState(Samples.SECOND))

    @Test
    fun joinOneMore() = join("join-one-more", JoinState(Step(1, 3), others = true))

    @Test
    fun joinAfterTheOfficeEmptiedThePhone() = join("join-emptied", JoinState(Step(1, 3), emptied = true))

    /** Robolectric has no camera, so a dark area stands for its picture. */
    @Composable
    private fun PretendedCamera() = Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
        Box(Modifier.weight(1f).fillMaxWidth().background(Color.DarkGray))
        Text(words(R.string.fill_scan_hint))
    }

    @Test
    fun scanAsksForTheCamera() = show("scan-ask") { ScanScreen(ScanState(Samples.SECOND), recording()) }

    @Test
    fun scan() = show("scan") { ScanScreen(ScanState(Samples.SECOND), recording()) { PretendedCamera() } }

    @Test
    fun scanOtherCode() = show("scan-other-code") {
        ScanScreen(ScanState(Samples.SECOND, ScanProblem.OTHER_CODE), recording()) { PretendedCamera() }
    }

    @Test
    fun scanPhoto() = show("scan-photo") {
        ScanScreen(ScanState(Samples.SECOND, busy = true), recording()) { PretendedCamera() }
    }

    private fun type(name: String, address: String = "", code: String = "", problem: String? = null) = show(name) {
        JoinTypeScreen(JoinTypeState(Samples.SECOND, typed(address), typed(code), problem), recording())
    }

    @Test
    fun type() = type("type")

    @Test
    fun typeWrongAddress() = type("type-wrong-address", "survey example", "7KQ2M-X4T9B", "bad_link")

    @Test
    fun typeWrongCode() = type("type-wrong-code", "survey.example.org", "7KQ2M", "bad_code")

    @Test
    fun typeLink() = type("type-link", "https://survey.example.org/collect/#e=7KQ2MX4T9B.k7Qd2mIl0Oab")

    @Test
    fun typeProblem() = type("type-problem", "survey.example.org", "7KQ2M-X4T9B", "storage_full")

    private fun check(name: String, stage: (Samples) -> JoinStage) = show(name) {
        JoinCheckScreen(JoinCheckState(Samples.SECOND, stage(it)), recording())
    }

    @Test
    fun asking() = check("check-asking") { JoinStage.Asking(it.address) }

    @Test
    fun askingSlowly() = check("check-asking-slowly") { JoinStage.Asking(it.address, slow = true) }

    @Test
    fun unanswered() = check("check-unanswered") { JoinStage.Unanswered(it.address, "no_connection") }

    @Test
    fun closedNetwork() = check("check-closed") { JoinStage.Unanswered(it.address, "local_network_closed") }

    @Test
    fun anotherServer() = check("check-wrong-server") { JoinStage.Unanswered(it.address, "wrong_site") }

    @Test
    fun foundByScanning() = check("check-found") { it.found }

    @Test
    fun foundByTyping() = check("check-compare") { it.found.copy(fingerprint = it.fingerprint) }

    @Test
    fun newKey() = check("check-new-key") { JoinStage.NewKey(it.organisation) }

    /** As it is when the store cannot be read: behind a locked screen, or after a wipe. */
    @Test
    fun newKeyOfAnAddress() = check("check-new-key-address") { JoinStage.NewKey(it.address) }

    @Test
    fun joining() = check("check-joining") { it.found.copy(joining = true) }

    @Test
    fun joiningSlowly() = check("check-joining-slowly") {
        it.found.copy(fingerprint = it.fingerprint, joining = true, slow = true)
    }

    @Test
    fun joiningFailed() = check("check-failed") { it.found.copy(problem = "server_error") }

    @Test
    fun codeUsed() = check("check-code-used") { it.found.copy(problem = "code_invalid") }

    @Test
    fun otherLetters() = check("check-different") { JoinStage.Different }

    // ---- Choosing a PIN ----

    private fun pin(name: String, change: ChoosePinState.() -> ChoosePinState) = show(
        name,
        looks = Look.All + Look.Sideways
    ) {
        ChoosePinScreen(ChoosePinState(Step(3, 4), it.bela.name).change(), recording())
    }

    @Test
    fun whyAPin() = pin("pin-why") { this }

    @Test
    fun stoppingFailed() = pin("pin-why-failed") { copy(problem = "storage_unavailable") }

    @Test
    fun stopJoining() = show("pin-stop", { press(R.string.collect_join_stop_yes) }) {
        ChoosePinScreen(ChoosePinState(Step(3, 4), it.bela.name), recording())
    }

    @Test
    fun newPin() = pin("pin-new") { copy(stage = PinStage.NEW, entered = 2) }

    @Test
    fun newPinTooShort() = pin("pin-too-short") {
        copy(stage = PinStage.NEW, least = 8, fault = PinFault.TOO_SHORT)
    }

    @Test
    fun newPinTooSimple() = pin("pin-too-simple") { copy(stage = PinStage.NEW, fault = PinFault.TOO_SIMPLE) }

    @Test
    fun newPinAgain() = pin("pin-again") { copy(stage = PinStage.AGAIN, entered = 6) }

    @Test
    fun newPinNotTheSame() = pin("pin-not-the-same") {
        copy(stage = PinStage.AGAIN, fault = PinFault.NOT_THE_SAME)
    }

    @Test
    fun newPinSaving() = pin("pin-saving") { copy(stage = PinStage.AGAIN, entered = 6, busy = true) }

    @Test
    fun newPinFailed() = pin("pin-failed") { copy(stage = PinStage.AGAIN, problem = "storage_full") }

    // ---- Unlocking ----

    private fun unlock(
        name: String,
        before: ComposeUiTest.() -> Unit = {},
        change: UnlockState.(Samples) -> UnlockState
    ) = show(name, { before() }, Look.All + Look.Sideways) { UnlockScreen(it.unlock.change(it), recording()) }

    @Test
    fun unlock() = unlock("unlock") { this }

    @Test
    fun unlockLongPin() = unlock("unlock-long-pin") { copy(entered = 9) }

    @Test
    fun unlockSharedPhone() = unlock("unlock-shared") {
        copy(person = it.long, people = listOf(it.bela, it.asim, it.long), unsent = it.unsent, entered = 3)
    }

    @Test
    fun unlockWho() = unlock("unlock-who", { press(R.string.collect_someone_else) }) {
        copy(people = listOf(it.bela, it.asim, it.long))
    }

    @Test
    fun unlockLanguage() = unlock("unlock-language", { press(R.string.common_language) }) { this }

    @Test
    fun unlockForgotten() = unlock("unlock-forgotten", { press(R.string.collect_pin_forgotten) }) {
        copy(drafts = 2)
    }

    @Test
    fun unlocking() = unlock("unlock-busy") { copy(entered = 6, busy = true) }

    @Test
    fun unlockWrong() = unlock("unlock-wrong") { copy(triesLeft = 8) }

    @Test
    fun unlockWait() = unlock("unlock-wait") { copy(triesLeft = 5, waitMs = 272_000) }

    @Test
    fun unlockLastTry() = unlock("unlock-last-try") { copy(triesFromBefore = 1) }

    @Test
    fun unlockLastTriesWait() = unlock("unlock-last-tries-wait") { copy(triesFromBefore = 3, waitMs = 872_000) }

    @Test
    fun unlockWithoutAName() = unlock("unlock-without-a-name") {
        copy(person = it.nameless, people = listOf(it.bela, it.nameless))
    }

    @Test
    fun unlockProblem() = unlock("unlock-problem") { copy(problem = "damaged") }

    @Test
    fun unlockPinLost() = unlock("unlock-pin-lost") { copy(pinLost = true, unsent = it.unsent) }

    @Test
    fun unlockTooLongOffline() = unlock("unlock-too-long-offline") {
        copy(offlineTooLong = true, unsent = Unsent(1, RecordState.OFFLINE))
    }

    @Test
    fun unlockConnecting() = unlock("unlock-connecting") { copy(offlineTooLong = true, connecting = true) }

    @Test
    fun unlockNotConnected() = unlock("unlock-not-connected") {
        copy(offlineTooLong = true, problem = "no_connection")
    }

    @Test
    fun unlockEmptied() = unlock("unlock-emptied") { copy(emptied = true) }

    // ---- What was there before ----

    private fun earlier(name: String, change: EarlierState.(Samples) -> EarlierState) = show(name) {
        EarlierScreen(EarlierState(it.left, EarlierStage.PIN, typed()).change(it), recording())
    }

    @Test
    fun earlierWho() = earlier("earlier-who") { copy(stage = EarlierStage.WHO) }

    @Test
    fun earlierPin() = earlier("earlier-pin") { this }

    @Test
    fun earlierWrongPin() = earlier("earlier-wrong-pin") { copy(wrongPin = "wrong_pin") }

    @Test
    fun earlierLastTries() = earlier("earlier-last-tries") {
        copy(it.left.copy(triesLeft = 2), wrongPin = "wrong_pin")
    }

    @Test
    fun earlierMoving() = earlier("earlier-moving") {
        copy(pin = typed("482913"), busy = true, moved = Moved(3, 8))
    }

    @Test
    fun earlierForgotten() = earlier("earlier-forgotten") { copy(stage = EarlierStage.WITHOUT_PIN) }

    @Test
    fun earlierWiped() = earlier("earlier-wiped") {
        copy(it.left.copy(name = "", drafts = 0, canOpen = false), EarlierStage.WITHOUT_PIN)
    }

    @Test
    fun earlierOnlyDrafts() = earlier("earlier-only-drafts") {
        copy(it.left.copy(waiting = 0), EarlierStage.WITHOUT_PIN)
    }

    @Test
    fun earlierFailed() = earlier("earlier-failed") {
        copy(pin = typed("482913"), problem = "storage_full")
    }

    @Test
    fun earlierNothing() = earlier("earlier-nothing") { copy(left = null) }

    @Test
    fun earlierLocked() = earlier("earlier-locked") { copy(left = null, wrongPin = "pin_locked") }

    @Test
    fun earlierLockedWithFinishedOnes() = earlier("earlier-locked-finished") {
        copy(it.left.copy(canOpen = false), EarlierStage.WITHOUT_PIN)
    }

    @Test
    fun earlierUnread() = earlier("earlier-unread") {
        copy(left = null, problem = "storage_unavailable", looked = false)
    }

    // ---- The first forms ----

    private fun first(name: String, change: FirstFormsState.(Samples) -> FirstFormsState) = show(name) {
        val forms = listOf(
            ComingForm(it.forms[0], ready = true),
            ComingForm(it.forms[1], ready = false, missing = 1_840_000),
            ComingForm(it.forms[2], ready = false)
        )
        val state = FirstFormsState(Step(4, 4), it.bela.name, forms, fetched = 2_360_000, whole = 4_200_000)
        FirstFormsScreen(state.change(it), recording())
    }

    @Test
    fun firstAsking() = first("first-asking") { copy(forms = null, fetched = 0, whole = 0) }

    @Test
    fun firstComing() = first("first-coming") { this }

    @Test
    fun firstOverMobileData() = first("first-mobile-data") { copy(metered = true) }

    @Test
    fun firstHeld() = first("first-held") {
        copy(metered = true, forms = forms.orEmpty().map { f -> f.copy(held = !f.ready) })
    }

    @Test
    fun firstOffline() = first("first-offline") { copy(offline = true) }

    @Test
    fun firstProblem() = first("first-problem") { copy(problem = "server_error", looking = true) }

    @Test
    fun firstReady() = first("first-ready") { copy(forms = it.forms.map { f -> ComingForm(f, ready = true) }) }

    @Test
    fun firstNone() = first("first-none") { copy(forms = emptyList()) }
}
