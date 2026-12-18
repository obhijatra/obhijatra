// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.AnswerOutcome
import io.github.obhijatra.app.engine.api.Position
import io.github.obhijatra.app.engine.api.QuestionKind
import io.github.obhijatra.app.engine.api.QuestionState
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test

/** Select-one answering and relevance through the facade, on an invented form. */
class ConsentFormTest {
    private val consent = QuestionState("/data/consent", QuestionKind.SELECT_ONE, true, false, listOf("yes", "no"))
    private val name = QuestionState("/data/name", QuestionKind.INPUT, false, false, emptyList())

    @Test
    fun answeringYesShowsTheHiddenQuestion() = runBlocking<Unit> {
        JavaRosaFormEngine().open(TestForms.consent.toByteArray()).use { session ->
            assertEquals(Position.BeginningOfForm, session.current())
            assertEquals(Position.Question(consent), session.next())
            assertEquals(Position.EndOfForm, session.next()) // the name question is hidden until "yes"
            assertEquals(Position.Question(consent), session.previous())
            assertEquals(AnswerOutcome.NOT_A_CHOICE, session.answerSelectOne("maybe"))
            assertEquals(AnswerOutcome.ACCEPTED, session.answerSelectOne("yes"))
            assertEquals(Position.Question(name), session.next())
            assertEquals(Position.EndOfForm, session.next())
        }
    }

    @Test
    fun answeringANonSelectQuestionIsAProgrammingError() = runBlocking<Unit> {
        JavaRosaFormEngine().open(TestForms.consent.toByteArray()).use { session ->
            session.next()
            session.answerSelectOne("yes")
            session.next()
            try {
                session.answerSelectOne("yes")
                fail("Answering an input question as select-one must throw.")
            } catch (expected: IllegalStateException) {
                assertTrue(expected.message.orEmpty().contains("select-one"))
            }
        }
    }

    @Test
    fun aClosedSessionRefusesCalls() = runBlocking<Unit> {
        val session = JavaRosaFormEngine().open(TestForms.consent.toByteArray())
        session.close()
        try {
            session.next()
            fail("A closed session must refuse calls.")
        } catch (expected: IllegalStateException) {
            assertTrue(expected.message.orEmpty().contains("closed"))
        }
    }
}
