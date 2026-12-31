// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.test.assertIsEnabled
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.click
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTouchInput
import io.github.obhijatra.app.core.designsystem.testing.Look
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.engine.api.FormErrorCode
import io.github.obhijatra.app.engine.api.FormException
import java.io.IOException
import kotlinx.coroutines.CompletableDeferred
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

/** The end of a form that takes its time, and one whose own rules are wrong. */
@Config(sdk = [36])
internal class FinishingTest : FormTest() {
    private val short = TestForm("Water points").named("/data/name")
        .ask("name", "Name of the place", "জায়গার নাম")
        .choose("open", "Is it open?", "এটি কি খোলা?", Triple("yes", "Yes", "হ্যাঁ"), Triple("no", "No", "না"))

    /** The pattern comes from an answer, so that nobody can know before that it is none. */
    private val mistaken = TestForm("Water points")
        .ask("pattern", "How are the codes written?", "কোড কীভাবে লেখা হয়?")
        .ask("code", "Code of the well", "নলকূপের কোড", rules = "constraint=\"regex(., /data/pattern)\"")
        .calculate("same", "regex('x', /data/pattern)")

    private val context get() = RuntimeEnvironment.getApplication()

    private fun Walk.mistake() {
        type("(x")
        next()
        type("7")
        next()
    }

    @Test
    fun `while the record is being stored nothing more can be answered`() {
        val state = open(short, correction = Correction("Please look again.", "Farzana", listOf("open")))
        show(state) {
            press("Is it open?")
            press("Yes")
            val storing = CompletableDeferred<Unit>().also { host.storing = it }
            val no = ui.onNodeWithText("No").fetchSemanticsNode().boundsInRoot.center
            ui.onNodeWithText(word(R.string.fill_save_correction)).performClick()
            until { state.isFinishing && host.drafts.isNotEmpty() }
            misses(R.string.fill_finishing)
            ui.mainClock.advanceTimeBy(500)
            sees(R.string.fill_finishing)
            ui.onNodeWithContentDescription(word(R.string.common_more_options)).assertIsNotEnabled()
            misses("No")
            ui.onRoot().performTouchInput { click(no) }
            storing.complete(Unit)
            await { state.finished != null }
            assertTrue(host.finished!!.xml, "<open>yes</open>" in host.finished!!.xml)
            misses(R.string.fill_finishing)
        }
    }

    @Test
    fun `when it could not be stored the form goes on`() {
        val state = open(short)
        show(state) {
            type("Three Palms")
            next()
            next()
            // The draft is safe by then; only what comes after it fails.
            assertTrue(wait { state.keep() })
            host.failure = IOException("full")
            press(R.string.fill_finalise)
            sees(R.string.fill_finish_failed)
            ui.onNodeWithContentDescription(word(R.string.common_more_options)).assertIsEnabled()
            back()
            press("Yes")
            next()
            press(R.string.fill_finalise)
            assertNotNull(host.finished)
        }
    }

    @Test
    fun `a rule that cannot be worked out is the form's mistake, and keeps nobody from finishing`() {
        val state = open(mistaken)
        show(state) {
            mistake()
            sees(R.string.fill_rules_failed)
            sees(word(R.string.fill_rules_failed_text, "names" to "same and Code of the well"))
            misses(R.string.fill_no_problems)
            press(R.string.fill_finalise)
            assertEquals(2, host.finished!!.errors.size)
        }
    }

    @Test
    fun `everyone can read it`() {
        for (look in listOf(Look.English, Look.Bangla, Look.BanglaSmallLarge, Look.Dark)) {
            shoot("end-rules-failed", look, mistaken) { mistake() }
        }
    }

    @Test
    fun `a pattern that is none is named when the form is refused`() {
        // The first is none; the second is one elsewhere, so nobody may say that it is written wrongly.
        for (pattern in listOf("[0-9{4}", "(?s)a.b")) {
            val said = whyNot("regex(., '$pattern')")
            assertTrue(said, "“code”" in said && pattern in said)
            assertFalse(said, "browser" in said || "wrongly" in said)
        }
    }

    @Test
    fun `one that could take minutes has words of its own`() =
        assertEquals(context.getString(R.string.errors_form_pattern_unsafe), whyNot("regex(., '(a)\\1+')"))

    @Test
    fun `where the words only say that there is a mistake, the details say which`() {
        val broken = refused("/data/name =")
        assertEquals(context.getString(R.string.fill_open_broken), context.openingProblem(broken))
        assertEquals("form_expression: /data/name =", supportDetails(broken))
        val nowhere = refused("instance('nowhere')/root/item[name = 'x']/label = 'x'")
        assertEquals(context.getString(R.string.fill_open_broken), context.openingProblem(nowhere))
        assertTrue(supportDetails(nowhere), "nowhere" in supportDetails(nowhere))
    }

    private fun whyNot(rule: String): String = context.openingProblem(refused(rule))

    private fun refused(rule: String): FormException {
        val form = TestForm().ask("code", "Code", "কোড", rules = "constraint=\"$rule\"")
        return assertThrows(FormException::class.java) { open(form) }
    }

    @Test
    fun `rules that take too long and repeats that are full are told in words`() {
        val slow = FormException(FormErrorCode.RULE_TOO_SLOW)
        assertEquals(context.getString(R.string.errors_rule_too_slow), context.openingProblem(slow))
        val full = FormException(FormErrorCode.REPEAT_FULL, mapOf("field" to "well", "most" to "1000"))
        assertEquals(
            "There can be at most 1,000 entries here, so no more can be added.",
            context.words(Trouble.of(full))
        )
    }
}
