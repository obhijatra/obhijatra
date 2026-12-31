// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.FormErrorCode
import io.github.obhijatra.app.engine.api.FormException
import io.github.obhijatra.app.engine.api.FormSession
import io.github.obhijatra.app.engine.api.FormSource
import io.github.obhijatra.app.engine.api.Move
import io.github.obhijatra.app.engine.api.ProblemKind
import io.github.obhijatra.app.engine.api.QuestionNode
import io.github.obhijatra.app.engine.api.QuestionType
import io.github.obhijatra.app.engine.api.Screen
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test

/** Answering a choice and relevance through the facade, on an invented form. */
class ConsentFormTest {
    private suspend fun open(): FormSession =
        JavaRosaFormEngine().load(FormSource(TestForms.consent.toByteArray())).open()

    private val Screen.question: QuestionNode? get() = page?.node as QuestionNode?

    private suspend fun FormSession.answer(answer: Answer?): Screen =
        setAnswer(checkNotNull(screen().question).id, answer)

    private suspend fun refusal(call: suspend () -> Any?): FormErrorCode {
        try {
            call()
        } catch (refused: FormException) {
            return refused.code
        }
        fail("The call must be refused.")
        error("unreachable")
    }

    @Test
    fun answeringYesShowsTheHiddenQuestion() = runBlocking<Unit> {
        open().use { session ->
            val consent = checkNotNull(session.screen().question)
            assertEquals("/data/consent", consent.path)
            assertEquals(QuestionType.SELECT_ONE, consent.type)
            assertTrue(consent.isRequired)
            assertFalse(consent.isReadOnly)
            assertEquals(listOf("yes", "no"), consent.choices.map { it.value })
            assertEquals(listOf("/data/consent"), session.pages().map { it.path }) // the name question is hidden
            assertNull(session.previous())

            assertEquals(FormErrorCode.ANSWER_INVALID, refusal { session.answer(Answer.One("maybe")) })
            assertNull(session.screen().question?.answer)
            val problem = (session.next() as Move.Problems).problems.single()
            assertEquals(ProblemKind.REQUIRED, problem.kind)

            assertEquals(Answer.One("yes"), session.answer(Answer.One("yes")).question?.answer)
            assertEquals("/data/name", (session.next() as Move.Moved).screen.question?.path)
            assertNull((session.next() as Move.Moved).screen.page)
            assertEquals("/data/name", session.previous()?.question?.path)
        }
    }

    @Test
    fun anAnswerOfAnotherKindIsRefused() = runBlocking<Unit> {
        open().use { session ->
            assertEquals(FormErrorCode.ANSWER_INVALID, refusal { session.answer(Answer.Text("yes")) })
            session.answer(Answer.One("yes"))
            session.next()
            assertEquals(FormErrorCode.ANSWER_INVALID, refusal { session.answer(Answer.One("yes")) })
        }
    }

    @Test
    fun aClosedSessionRefusesCalls() = runBlocking<Unit> {
        val session = open()
        session.close()
        session.close()
        assertEquals(FormErrorCode.SESSION_CLOSED, refusal { session.next() })
        assertEquals(FormErrorCode.SESSION_CLOSED, refusal { session.save() })
    }
}
