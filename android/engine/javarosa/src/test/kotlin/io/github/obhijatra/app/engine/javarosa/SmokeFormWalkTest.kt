// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.AnswerOutcome
import io.github.obhijatra.app.engine.api.FormSession
import io.github.obhijatra.app.engine.api.Position
import io.github.obhijatra.app.engine.api.QuestionKind
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withContext
import org.javarosa.core.services.PropertyManager
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Opens the two downloaded forms through the facade and walks them from start to end, moving each
 * step from a different thread. It records exactly what it did and claims nothing more.
 */
class SmokeFormWalkTest {
    private class Walk {
        var steps = 0
        var questions = 0
        var questionsAfterConsent = 0
        var repeatPrompts = 0
        var consentStep = -1
        var pathAtConsentPlusSix = ""
    }

    private suspend fun walk(session: FormSession, consentPath: String?): Walk {
        val walk = Walk()
        var position = session.current()
        assertEquals(Position.BeginningOfForm, position)
        while (position != Position.EndOfForm) {
            check(walk.steps < MAX_STEPS) { "No end of form after $MAX_STEPS steps." }
            // Every other step is asked from an I/O thread, so calls really arrive from different threads.
            position = if (walk.steps % 2 == 0) withContext(Dispatchers.IO) { session.next() } else session.next()
            walk.steps++
            if (walk.consentStep > 0 && walk.steps == walk.consentStep + 6) {
                walk.pathAtConsentPlusSix = (position as? Position.Question)?.state?.path.orEmpty()
            }
            when (position) {
                is Position.RepeatPrompt -> walk.repeatPrompts++

                is Position.Question -> {
                    walk.questions++
                    if (walk.consentStep > 0) walk.questionsAfterConsent++
                    if (position.state.path == consentPath) {
                        assertEquals(QuestionKind.SELECT_ONE, position.state.kind)
                        assertTrue("yes" in position.state.choiceValues)
                        assertEquals(AnswerOutcome.ACCEPTED, session.answerSelectOne("yes"))
                        walk.consentStep = walk.steps
                    }
                }

                else -> Unit
            }
        }
        return walk
    }

    @Test
    fun whoVerbalAutopsyWalksPastConsent() = runBlocking<Unit> {
        val form = SmokeForm.WHO_VERBAL_AUTOPSY
        val bytes = SmokeForms.load(form)
        val started = System.nanoTime()
        JavaRosaFormEngine().open(bytes).use { session ->
            val openMillis = (System.nanoTime() - started) / 1_000_000
            val walk = walk(session, CONSENT_PATH)
            // JavaRosa's own WhoVATest reaches consent after 14 steps and Id10019 six steps later.
            assertEquals(14, walk.consentStep)
            assertEquals("/data/consented/deceased_CRVS/info_on_deceased/Id10019", walk.pathAtConsentPlusSix)
            assertTrue(walk.questionsAfterConsent > 0)
            val back = session.previous()
            assertNotEquals(Position.EndOfForm, back)
            Evidence.write(
                "walk-1-who-va",
                listOf(
                    "#### WHO verbal-autopsy form, JavaRosa ${Evidence.javaRosaVersion}",
                    "- Downloaded at test time from JavaRosa's repository (commit 297297fe3c23) and accepted only " +
                        "because its size (${form.size} bytes), git blob SHA-1 and SHA-256 matched; not kept here.",
                    "- First open in this test run: $openMillis ms on GitHub's computer (includes start-up work). " +
                        "Not a pass mark and not phone evidence.",
                    "- Walked forward from the start to the end of the form: ${walk.steps} steps, " +
                        "${walk.questions} questions reached, ${walk.questionsAfterConsent} of them after consent.",
                    "- One answer given: consent (Id10013) = yes, at step ${walk.consentStep}, as in JavaRosa's own " +
                        "WhoVATest; step ${walk.consentStep + 6} was Id10019, as in that test.",
                    "- Every other question was left blank, so questions that depend on other answers stayed hidden " +
                        "and were not reached. This is NOT a full walk of the form.",
                    "- One step back from the end reached: ${describe(back)}."
                )
            )
        }
    }

    @Test
    fun childVaccinationWalksToTheEnd() = runBlocking<Unit> {
        val form = SmokeForm.CHILD_VACCINATION
        JavaRosaFormEngine().open(SmokeForms.load(form)).use { session ->
            assertSame(NoDeviceProperties, PropertyManager.`__`())
            val walk = walk(session, consentPath = null)
            val back = session.previous()
            assertNotEquals(Position.EndOfForm, back)
            Evidence.write(
                "walk-2-child-vaccination",
                listOf(
                    "#### Child-vaccination form, JavaRosa ${Evidence.javaRosaVersion}",
                    "- Downloaded at test time and accepted only because its size (${form.size} bytes), git blob " +
                        "SHA-1 and SHA-256 matched; not kept here.",
                    "- Walked forward with no answers at all: ${walk.steps} steps, ${walk.questions} questions " +
                        "reached, ${walk.repeatPrompts} add-another-repeat points passed without adding one.",
                    "- The engine's property manager was NoDeviceProperties (checked), so the form's deviceid " +
                        "and phonenumber preloads got no device details (DevicePropertiesTest checks they are empty).",
                    "- Questions that depend on answers stayed hidden. This is NOT a full walk of the form.",
                    "- One step back from the end reached: ${describe(back)}."
                )
            )
        }
    }

    private fun describe(position: Position): String = when (position) {
        is Position.Question -> "question ${position.state.path}"
        is Position.Group -> "group ${position.path}"
        is Position.RepeatInstance -> "repeat ${position.path}"
        is Position.RepeatPrompt -> "add-another-repeat point ${position.path}"
        Position.BeginningOfForm -> "the beginning of the form"
        Position.EndOfForm -> "the end of the form"
    }

    private companion object {
        const val MAX_STEPS = 20_000
        const val CONSENT_PATH = "/data/respondent_backgr/Id10013"
    }
}
