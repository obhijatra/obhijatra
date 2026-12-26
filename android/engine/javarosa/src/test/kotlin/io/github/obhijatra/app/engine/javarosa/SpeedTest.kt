// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.FinaliseResult
import io.github.obhijatra.app.engine.api.FormFiles
import io.github.obhijatra.app.engine.api.FormSession
import io.github.obhijatra.app.engine.api.FormSource
import io.github.obhijatra.app.engine.api.Move
import io.github.obhijatra.app.engine.api.NodeId
import io.github.obhijatra.app.engine.api.QuestionNode
import io.github.obhijatra.app.engine.api.QuestionType
import io.github.obhijatra.app.engine.api.SessionOptions
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Test

/**
 * How long the things take that a person waits for. The times are of the computer that runs the tests, not of a phone;
 * the limits here are wide, and only there to notice work that grows with the square of the form.
 */
class SpeedTest {
    private class Times {
        private val byName = LinkedHashMap<String, MutableList<Double>>()

        suspend fun <T> of(name: String, call: suspend () -> T): T {
            val started = System.nanoTime()
            return call().also { byName.getOrPut(name, ::ArrayList).add((System.nanoTime() - started) / 1e6) }
        }

        fun longest(name: String): Double = byName.getValue(name).max()

        fun middle(name: String): Double = byName.getValue(name).sorted().let { it[it.size / 2] }

        fun lines(): List<String> = listOf("| Step | Times | First | Middle | Longest |", "|---|---|---|---|---|") +
            byName.map { (name, all) ->
                val figures =
                    listOf(all.first(), middle(name), longest(name)).joinToString(" | ") { "%.1f ms".format(it) }
                "| $name | ${all.size} | $figures |"
            }
    }

    private fun answerTo(question: QuestionNode): Answer? = when (question.type) {
        QuestionType.TEXT -> Answer.Text("Some words")
        QuestionType.INTEGER -> Answer.Number(7.0)
        QuestionType.DECIMAL -> Answer.Number(2.5)
        QuestionType.DATE -> Answer.Date("2026-12-26")
        QuestionType.TIME -> Answer.Time("10:30")
        QuestionType.SELECT_ONE -> question.choices.firstOrNull()?.let { Answer.One(it.value) }
        QuestionType.SELECT_MULTIPLE -> question.choices.take(1).map { it.value }.ifEmpty { null }?.let(Answer::Several)
        else -> null
    }

    /** From the first page to the end, answering all that is asked. Gives the number of answers. */
    private suspend fun fillIn(session: FormSession, times: Times): Int {
        val asked = HashSet<NodeId>()
        var answers = 0
        var page = session.screen().page
        while (page != null) {
            // An answer can bring up more questions on the page, or hide some.
            var question = page.questions.firstOrNull { asked.add(it.id) }
            while (question != null) {
                val now = question
                val answer = answerTo(now).takeIf { !now.isReadOnly }
                if (answer != null) {
                    page = times.of("answer a question") { session.setAnswer(now.id, answer) }.page
                    answers++
                }
                question = page?.questions?.firstOrNull { asked.add(it.id) }
            }
            page = when (val move = times.of("go to the next page") { session.next() }) {
                is Move.Moved -> move.screen.page
                is Move.AddAnother -> (session.next(leave = move.repeat.id) as Move.Moved).screen.page
                is Move.Problems -> move.screen.page?.let { pageAfter(session, it.ref.path) }
            }
        }
        return answers
    }

    private suspend fun pageAfter(session: FormSession, path: String) = session.pages().let { pages ->
        val next = pages.getOrNull(pages.indexOfFirst { it.path == path } + 1)?.id
        (next?.let { session.goTo(it) } ?: session.goToEnd()).page
    }

    private class Measured(val times: Times, val answers: Int, val result: FinaliseResult) {
        override fun toString(): String = "$answers answers; " + when (result) {
            is FinaliseResult.Ready -> "a record of ${result.record.xml.length} characters"
            is FinaliseResult.Problems -> "${result.problems.size} answers against a rule of the form"
        }

        /** All that must hold for every form. The figures come with the message when it does not. */
        fun mustBeQuick() {
            val figures = times.lines().joinToString("\n")
            assertTrue(figures, times.longest("read the form") < LONGEST_MILLIS)
            assertTrue(figures, times.longest("finalise") < LONGEST_MILLIS)
            assertTrue(figures, times.middle("answer a question") < MIDDLE_MILLIS)
        }
    }

    private suspend fun measure(name: String, xml: ByteArray, files: FormFiles, rounds: Int): Measured {
        val times = Times()
        lateinit var last: Measured
        repeat(rounds) {
            val form = times.of("read the form") { JavaRosaFormEngine().load(FormSource(xml, files)) }
            val draft = times.of("open a new record") { form.open() }.use { session ->
                val answers = fillIn(session, times)
                times.of("list the pages") { session.pages() }
                times.of("list the questions") { session.outline() }
                val draft = times.of("save a draft") { session.save() }
                val result = times.of("finalise") { session.finalise() }
                last = Measured(times, answers, result)
                draft
            }
            times.of("open the draft") { form.open(SessionOptions(draft = draft)) }.close()
        }
        val title = "#### $name, JavaRosa ${Evidence.javaRosaVersion}, on the computer that ran the tests"
        val note = "- $rounds times over: $last. \"First\" can be slow because Java was still warming up."
        Evidence.write("speed-${name.lowercase().replace(' ', '-')}", listOf(title, note, "") + times.lines())
        return last
    }

    @Test
    fun aFormOf500QuestionsAndAListOf10000RowsStaysQuick() = runBlocking<Unit> {
        val xml = LargeForm.xml.toByteArray()
        val measured = measure("Made-up form of 500 questions", xml, LargeForm.files, rounds = 5)
        // All but two questions of the first section, which depend on answers that it does not get.
        assertEquals(LargeForm.QUESTIONS - 2, measured.answers)
        val record = (measured.result as FinaliseResult.Ready).record.xml
        assertTrue(record, "<q1>village_00000</q1>" in record && "<people>100</people>" in record)
        // 7 and 2.5 in each of the other 49 sections.
        assertTrue(record, "<total>465.5</total>" in record)
        measured.mustBeQuick()
    }

    @Test
    fun theLargestSharedFormStaysQuick() = runBlocking<Unit> {
        val suite = ConformanceSuite.find()
        assumeTrue("There are no shared forms here.", suite.hasCases)
        measure("Largest shared form", suite.largestForm(), FormFiles.NONE, rounds = 5).mustBeQuick()
    }

    @Test
    fun theWhoVerbalAutopsyFormStaysQuick() = runBlocking<Unit> {
        val xml = SmokeForms.load(SmokeForm.WHO_VERBAL_AUTOPSY)
        measure("WHO verbal autopsy form", xml, FormFiles.NONE, rounds = 3).mustBeQuick()
    }

    private companion object {
        const val LONGEST_MILLIS = 20_000.0
        const val MIDDLE_MILLIS = 500.0
    }
}
