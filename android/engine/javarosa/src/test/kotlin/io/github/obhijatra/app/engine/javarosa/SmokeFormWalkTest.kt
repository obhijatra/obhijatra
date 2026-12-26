// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.FormDefinition
import io.github.obhijatra.app.engine.api.FormNode
import io.github.obhijatra.app.engine.api.FormSession
import io.github.obhijatra.app.engine.api.FormSource
import io.github.obhijatra.app.engine.api.GroupNode
import io.github.obhijatra.app.engine.api.Move
import io.github.obhijatra.app.engine.api.NoteNode
import io.github.obhijatra.app.engine.api.Page
import io.github.obhijatra.app.engine.api.QuestionNode
import io.github.obhijatra.app.engine.api.QuestionType
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withContext
import org.javarosa.core.services.PropertyManager
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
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
        var pages = 0
        var blanksPassed = 0
        var repeatPrompts = 0
        val questions = ArrayList<String>()
    }

    private suspend fun walk(session: FormSession, answers: Answering): Walk {
        val walk = Walk()
        var page = session.screen().page
        while (page != null) {
            check(walk.steps < MAX_STEPS) { "No end of form after $MAX_STEPS steps." }
            walk.pages++
            for (question in shownOn(page)) {
                walk.questions.add(genericPath(question))
                if (question is QuestionNode) answer(session, question, answers)
            }
            page = next(session, walk)
        }
        return walk
    }

    private fun genericPath(node: FormNode): String = node.path.replace(Regex("""\[\d+]"""), "")

    private suspend fun answer(session: FormSession, question: QuestionNode, answers: Answering) {
        val isChoice = question.type == QuestionType.SELECT_ONE
        val choices = if (isChoice) question.choices.map { it.value } else emptyList()
        val answer = answers.at(genericPath(question), choices) ?: return
        session.setAnswer(question.id, if (isChoice) Answer.One(answer) else Answer.Number(answer.toDouble()))
    }

    /** Every other step is asked from an I/O thread, so calls really arrive from different threads. */
    private suspend fun next(session: FormSession, walk: Walk): Page? {
        walk.steps++
        val move = if (walk.steps % 2 == 0) withContext(Dispatchers.IO) { session.next() } else session.next()
        return when (move) {
            is Move.Moved -> move.screen.page

            is Move.AddAnother -> {
                walk.repeatPrompts++
                (session.next(leave = move.repeat.id) as Move.Moved).screen.page
            }

            // A question that has to be answered. The walk gives no answers, so it goes past.
            is Move.Problems -> {
                walk.blanksPassed++
                val pages = session.pages()
                val following = pages.getOrNull(pages.indexOf(move.screen.page?.ref) + 1)
                (following?.id?.let { session.goTo(it) } ?: session.goToEnd()).page
            }
        }
    }

    private fun shownOn(page: Page): List<FormNode> = page.nodes.flatMap(::shownIn)

    private fun shownIn(node: FormNode): List<FormNode> = when {
        !node.isRelevant -> emptyList()
        node is GroupNode -> node.children.flatMap(::shownIn)
        node is QuestionNode || node is NoteNode -> listOf(node)
        else -> emptyList()
    }

    private suspend fun load(form: SmokeForm): FormDefinition =
        JavaRosaFormEngine().load(FormSource(SmokeForms.load(form)))

    @Test
    fun whoVerbalAutopsyWalksPastConsent() = runBlocking<Unit> {
        val form = SmokeForm.WHO_VERBAL_AUTOPSY
        val bytes = SmokeForms.load(form)
        val plain = EngineDispatcher.run { PlainWalk(bytes, CONSENT_PATH, CONSENT_ONLY) }
        // JavaRosa's own WhoVATest reaches consent after 14 steps and Id10019 six steps later.
        assertEquals(14, plain.consentStep)
        assertEquals("/data/consented/deceased_CRVS/info_on_deceased/Id10019", plain.pathAtConsentPlusSix)

        val started = System.nanoTime()
        load(form).open().use { session ->
            val openMillis = (System.nanoTime() - started) / 1_000_000
            val walk = walk(session, CONSENT_ONLY)
            assertEquals(plain.questions, walk.questions)
            val afterConsent = walk.questions.size - 1 - walk.questions.indexOf(CONSENT_PATH)
            assertTrue(afterConsent > 0)
            val back = session.previous()?.page
            assertNotNull(back)
            Evidence.write(
                "walk-1-who-va",
                listOf(
                    "#### WHO verbal-autopsy form, JavaRosa ${Evidence.javaRosaVersion}",
                    "- Downloaded at test time from JavaRosa's repository (commit 297297fe3c23) and accepted only " +
                        "because its size (${form.size} bytes), git blob SHA-1 and SHA-256 matched; not kept here.",
                    "- Opened in this test run in $openMillis ms on GitHub's computer. " +
                        "Not a pass mark and not phone evidence.",
                    "- Walked forward from the start to the end of the form: ${walk.pages} pages with " +
                        "${walk.questions.size} questions and notes, $afterConsent of them after consent.",
                    "- They are the same ones, in the same order, as JavaRosa's own controller gives for this form.",
                    "- One answer given: consent (Id10013) = yes, at step ${plain.consentStep} of JavaRosa's own " +
                        "walk, as in its WhoVATest; step ${plain.consentStep + 6} was Id10019, as in that test.",
                    "- Every other question was left blank (${walk.blanksPassed} pages say an answer is needed), so " +
                        "questions that depend on other answers stayed hidden. This is NOT a full walk of the form.",
                    "- One step back from the end reached: ${back?.ref?.path}."
                )
            )
        }
    }

    @Test
    fun childVaccinationWalksToTheEnd() = runBlocking<Unit> {
        val form = SmokeForm.CHILD_VACCINATION
        load(form).open().use { session ->
            assertSame(NoDeviceProperties, PropertyManager.`__`())
            val walk = walk(session, NOTHING)
            val bytes = SmokeForms.load(form)
            val plain = EngineDispatcher.run { PlainWalk(bytes, consentPath = null, NOTHING) }.questions
            // JavaRosa asks the first question of a household before it is known that there is one. Here a counted
            // repeat without a number has no entries, as in the browser (conformance/cases/counted.json).
            assertEquals(plain - "/data/household/inHome", walk.questions)
            val back = session.previous()?.page
            assertNotNull(back)
            Evidence.write(
                "walk-2-child-vaccination",
                listOf(
                    "#### Child-vaccination form, JavaRosa ${Evidence.javaRosaVersion}",
                    "- Downloaded at test time and accepted only because its size (${form.size} bytes), git blob " +
                        "SHA-1 and SHA-256 matched; not kept here.",
                    "- Walked forward with no answers at all: ${walk.pages} pages with ${walk.questions.size} " +
                        "questions, the same ones in the same order as JavaRosa's own controller gives, except for " +
                        "one in a repeat that has no number of entries yet; ${walk.repeatPrompts} add-another-repeat points passed without adding one.",
                    "- The engine's property manager was NoDeviceProperties (checked), so the form's deviceid " +
                        "and phonenumber preloads got no device details (DevicePropertiesTest checks they are empty).",
                    "- Questions that depend on answers stayed hidden. This is NOT a full walk of the form.",
                    "- One step back from the end reached: ${back?.ref?.path}."
                )
            )
        }
    }

    /** Yes to whatever can be answered with yes: with it nearly every question of both forms comes up. */
    @Test
    fun withManyAnswersTheSameQuestionsComeInTheSameOrder() = runBlocking<Unit> {
        val lines = SmokeForm.entries.map { form ->
            val bytes = SmokeForms.load(form)
            val plain = EngineDispatcher.run { PlainWalk(bytes, consentPath = null, YES) }.questions
            val walk = load(form).open().use { walk(it, YES) }
            assertEquals(plain, walk.questions)
            "- ${form.fileName}: ${walk.questions.size} questions and notes on ${walk.pages} pages."
        }
        Evidence.write(
            "walk-3-many-answers",
            listOf(
                "#### Both forms with every yes-or-no question answered yes, JavaRosa ${Evidence.javaRosaVersion}",
                "- The facade and JavaRosa's own controller gave the same questions in the same order."
            ) + lines
        )
    }

    private companion object {
        val NOTHING = Answering { _, _ -> null }
        val CONSENT_ONLY = Answering { path, _ -> if (path == CONSENT_PATH) "yes" else null }
        val YES = Answering { path, choices ->
            when {
                path == "/data/building_type" -> "single"
                path == "/data/household/childNum" -> "2"
                "yes" in choices -> "yes"
                else -> choices.firstOrNull()
            }
        }
        const val MAX_STEPS = 20_000
        const val CONSENT_PATH = "/data/respondent_backgr/Id10013"
    }
}
