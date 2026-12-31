// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import androidx.compose.runtime.Composable
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.hasScrollToNodeAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollToNode
import io.github.obhijatra.app.core.designsystem.testing.Look
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** One finished record in every state, as pictures. */
@OptIn(ExperimentalTestApi::class)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36])
class RecordScreenTest {
    @Composable
    private fun sent(review: Review = Review.NONE) =
        record("d", Stage.SENT, say("Kajol’s household", "কাজলের খানা"), review = review)

    @Composable
    private fun coming() =
        record("b", Stage.WAITING, say("Asim’s household", "আসিমের খানা"), arrived = 1_250_000, size = 4_800_000)

    @Composable
    private fun refused(reason: String) =
        record("a", Stage.ATTENTION, say("Mokbul’s household", "মকবুলের খানা"), reason = reason)

    @Composable
    private fun depth() = say("Please check the depth of the well.", "নলকূপের গভীরতা আবার দেখে নিন।")

    private fun show(name: String, sending: Sending = frame().sending, page: @Composable () -> RecordPage) =
        picture(name) { RecordScreen(RecordScreenState(sending, Loaded.Here(page())), RecordActions()) }

    @Test
    fun theOfficeAsks() = picture("record-asks", Look.All) {
        val correction = corrections().first()
        val record = sent(Review.HAS_ISSUES).copy(title = correction.title)
        val page = RecordPage(record, "wells", files = 2, note = correction.note, mayCorrect = true)
        RecordScreen(RecordScreenState(frame().sending, Loaded.Here(page)), RecordActions())
    }

    @Test
    fun aCorrectionWasBegun() = show("record-correcting") {
        val begun = CorrectionOf("x", finished = false)
        RecordPage(sent(Review.HAS_ISSUES), "wells", note = depth(), correction = begun)
    }

    @Test
    fun corrected() = show("record-corrected") {
        val finished = CorrectionOf("x", finished = true)
        RecordPage(sent(Review.HAS_ISSUES).copy(corrected = true), "wells", note = depth(), correction = finished)
    }

    @Test
    fun approved() = show("record-approved") {
        RecordPage(
            sent(Review.APPROVED),
            "wells",
            files = 1,
            note = say("Thank you, all clear.", "ধন্যবাদ, সব ঠিক আছে।"),
            isCorrection = true,
            corrects = "a",
            endToEnd = true,
            listsWaiting = true
        )
    }

    @Test
    fun sentAndMayBeCorrected() = show("record-sent") { RecordPage(sent(), "wells", mayCorrect = true) }

    @Test
    fun onItsWay() = show("record-sending") { RecordPage(coming().copy(onTheWay = true), "wells", files = 3) }

    @Test
    fun waits() = show("record-waiting", WAITING) { RecordPage(coming(), "wells", mayCorrect = true) }

    @Test
    fun waitsAfterAFault() = show("record-waiting-longer") {
        RecordPage(coming().copy(reason = "no_connection", nextTry = NOW + 7 * MINUTE), "wells")
    }

    @Test
    fun refused() = picture("record-attention") {
        val page = RecordPage(refused("not_allowed"), "wells")
        RecordScreen(
            RecordScreenState(frame().sending, Loaded.Here(page), problem = "server_error"),
            RecordActions()
        )
    }

    @Composable
    private fun lost(): RecordPage {
        val name = WELLS.shown()
        val choices = listOf(
            FormChoice("w1", name, "3", say("Water in the river villages", "নদীর গ্রামের পানি")),
            FormChoice("w2", name, "3", say("Hill villages", "টিলার গ্রাম"))
        )
        return RecordPage(refused("unknown_form"), "wells", choices = choices)
    }

    @Test
    fun formInAnotherProject() = show("record-send-as") { lost() }

    @Test
    fun sendItThere() = picture(
        "record-send-as-ask",
        before = {
            val hill = hasText("Hill villages") or hasText("টিলার গ্রাম")
            onNode(hasScrollToNodeAction()).performScrollToNode(hill)
            onNode(hill).performClick()
        }
    ) { RecordScreen(RecordScreenState(frame().sending, Loaded.Here(lost())), RecordActions()) }

    @Test
    fun goneOrNewerElsewhere() = show("record-gone") {
        RecordPage(sent(), "wells", elsewhere = true, gone = true)
    }

    @Test
    fun handedInWhileOpen() = picture("record-handed-in", Look.All) {
        RecordScreen(RecordScreenState(page = Loaded.Failed("not_found"), handedIn = coming()), RecordActions())
    }

    @Test
    fun notThere() = picture("record-failed") {
        RecordScreen(RecordScreenState(page = Loaded.Failed("not_found")), RecordActions())
    }

    @Test
    fun notReadAgain() = picture("record-stale") {
        val page = Loaded.Here(RecordPage(sent(), "wells"), stale = "damaged")
        RecordScreen(RecordScreenState(page = page), RecordActions())
    }
}
