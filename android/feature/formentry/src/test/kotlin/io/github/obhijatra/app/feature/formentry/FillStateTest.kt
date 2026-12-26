// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.material3.Text
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.FormException
import io.github.obhijatra.app.engine.api.QuestionNode
import io.github.obhijatra.app.engine.api.RepeatNode
import io.github.obhijatra.app.engine.api.SavedRecord
import io.github.obhijatra.app.engine.api.SessionMode
import io.github.obhijatra.app.engine.api.SessionOptions
import java.io.IOException
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36])
internal class FillStateTest : FormTest() {
    private fun FillState.settled() = until { !isBusy }

    private fun FillState.go() {
        next()
        settled()
    }

    private val FillState.question: QuestionNode get() = view.page!!.questions.first()

    private fun FillState.type(text: String, question: QuestionNode = this.question) {
        val whole = question.type.key == "integer"
        answers.field(question, listOf("")) { (typed) ->
            if (whole) {
                readNumber(typed, whole = true)
            } else {
                Reading.Read(
                    Answer.Text(typed).takeIf { typed.isNotEmpty() }
                )
            }
        }.put(listOf(text))
    }

    private fun saved(state: FillState): String {
        assertTrue(wait { state.keep() })
        return host.drafts.last().xml
    }

    private val two = TestForm()
        .ask("name", "What is your name?", "আপনার নাম কী?", rules = "required=\"true()\"")
        .ask("age", "How old are you?", "আপনার বয়স কত?", "int", rules = "constraint=\". &lt; 120\"")

    @Test
    fun `what is typed is read when the person goes on`() {
        val state = open(two)
        state.type("Rahima")
        assertEquals(null, state.question.answer)
        state.go()
        assertEquals("age", state.question.field)
        state.type("৩৩")
        state.go()
        assertEquals(Stand.END, state.view.stand)
        assertEquals(2, state.review?.answered)
        assertTrue("<age>33</age>" in saved(state))
    }

    @Test
    fun `a mistake holds the person up, going back does not`() {
        val state = open(two)
        state.go()
        assertEquals("name", state.question.field)
        assertEquals(R.string.fill_answer_missing, state.answers.faultOf(state.question)?.words)
        assertEquals(At.Fault(state.question.id), state.arrival.at)
        state.type("Rahima")
        state.go()
        state.type("many")
        state.go()
        assertEquals(R.string.fill_number_letters, state.answers.faultOf(state.question)?.words)
        state.previous()
        state.settled()
        assertEquals("name", state.question.field)
        state.go()
        // It is still there as it was typed.
        assertEquals(listOf("many"), state.answers.field(state.question, listOf("")) { error("Known already") }.texts)
        state.type("130")
        state.go()
        assertEquals(130.0, state.answers.faultOf(state.question)?.entered)
    }

    @Test
    fun `text that cannot be read is a problem at the end and stops finishing`() {
        val state = open(two)
        state.type("Rahima")
        state.go()
        state.type("many")
        state.goToEnd()
        state.settled()
        assertEquals(listOf("age"), state.review?.problems?.map { it.field })
        assertEquals(0, state.review?.skipped)
        state.finish()
        state.settled()
        assertNull(host.finished)
        assertEquals(At.Problems, state.arrival.at)
        state.goTo(state.review!!.problems.first().question)
        state.settled()
        state.type("33")
        state.go()
        state.finish()
        state.settled()
        assertTrue("<age>33</age>" in host.finished!!.xml)
        assertEquals(Stand.FINISHED, state.view.stand)
    }

    @Test
    fun `a second press on the way is left out`() {
        val state = open(two)
        state.type("Rahima")
        state.next()
        state.next()
        state.settled()
        assertEquals("age", state.question.field)
    }

    @Test
    fun `a form that was only looked into leaves no draft`() {
        val state = open(two)
        assertTrue(wait { state.keep() })
        assertTrue(host.drafts.isEmpty())
        assertFalse(state.hasAnswers)
        state.type("Rahima")
        assertTrue(wait { state.keep() })
        assertEquals(1, host.drafts.size)
        assertTrue(state.hasAnswers)
    }

    @Test
    fun `a draft that could not be saved keeps the form open`() {
        val state = open(two)
        state.type("Rahima")
        host.failure = HostProblem("There is no room.")
        state.leave()
        until { state.save.failure != null }
        assertFalse(host.hasLeft)
        state.leave()
        until { host.hasLeft }
        assertNull(state.save.failure)
    }

    @Test
    fun `a draft goes on where it was left`() {
        val state = open(two)
        state.type("Rahima")
        state.go()
        saved(state)
        val again = open(two, SessionOptions(draft = host.drafts.last()))
        assertEquals("age", again.question.field)
    }

    private val family = TestForm()
        .repeat("member", "Household member", "খানার সদস্য") {
            ask("name", "Name", "নাম")
            ask("photo", "Photo", "ছবি", "binary", "upload", attributes = "mediatype=\"image/*\"")
        }
        .ask("end", "Anything else?", "আর কিছু?")

    private val FillState.repeat get() = view.page!!.node as RepeatNode

    private fun FillState.addMember(name: String) {
        entries.add(repeat.id)
        settled()
        type(name)
        go()
    }

    @Test
    fun `entries are added, told apart, taken out and put back`() {
        val state = open(family)
        assertTrue(state.repeat.entries.isEmpty())
        state.addMember("Rahima")
        assertEquals(listOf(1 to 1), state.view.spot.entries.map { it.position to it.of })
        state.answers.giveFile(state.question, "image/jpeg", null, { byteArrayOf(1, 2, 3).inputStream() })
        state.settled()
        saved(state)
        val photo = host.files.keys.single()
        state.go()
        assertEquals(1, state.adding?.entries)
        state.answerAdding(true)
        state.settled()
        assertEquals(listOf(2 to 2), state.view.spot.entries.map { it.position to it.of })
        state.type("Karim")
        state.goTo(state.view.page!!.trail.first().id)
        state.settled()
        val first = state.repeat.entries.first()
        assertEquals("Rahima", (state.entries.details(first)!!.first.first().answer as Answer.Text).text)

        state.entries.askToRemove(first, null)
        state.settled()
        assertEquals(2, state.entries.asked?.answers)
        state.entries.answer(true)
        state.settled()
        assertEquals(1, state.repeat.entries.size)
        // Its photo stays for as long as it can come back.
        saved(state)
        assertEquals(setOf(photo), host.files.keys)
        state.entries.putBack()
        state.settled()
        assertTrue("Rahima" in saved(state))
        assertEquals(setOf(photo), host.files.keys)

        state.entries.askToRemove(state.repeat.entries.first(), null)
        state.settled()
        state.entries.answer(true)
        state.settled()
        state.entries.forgetUndo()
        saved(state)
        assertTrue(host.files.isEmpty())
    }

    @Test
    fun `a new photo takes the place of the old one`() {
        val state = open(
            TestForm().ask("photo", "Photo", "ছবি", "binary", "upload", attributes = "mediatype=\"image/*\"")
        )
        repeat(2) { n ->
            state.answers.giveFile(state.question, "image/jpeg", null, { byteArrayOf(n.toByte()).inputStream() })
            state.settled()
        }
        saved(state)
        assertEquals(1, host.files.size)
        assertEquals(1, host.files.values.single().single().toInt())
        host.failure = IOException("The disk is full")
        state.answers.giveFile(state.question, "image/jpeg", null, { byteArrayOf(3).inputStream() })
        state.settled()
        assertEquals(Trouble(R.string.fill_finish_failed), state.trouble)
        assertNotNull(state.question.answer)
    }

    @Test
    fun `a correction begins with what the office asked`() {
        val state = open(two)
        state.type("Rahima")
        state.go()
        state.type("33")
        state.goToEnd()
        state.settled()
        state.finish()
        state.settled()
        val record = SavedRecord(host.finished!!.xml)
        val options = SessionOptions(SessionMode.EDIT, record = record)
        val again = open(two, options, Correction("Is she really 33?", "Farzana", listOf("age")))
        assertEquals(Stand.REQUEST, again.view.stand)
        assertFalse(again.request!!.rows.single().isChanged)
        again.goTo(again.request!!.rows.single().question.id)
        again.settled()
        assertEquals(Stand.PAGE, again.view.stand)
        again.type("34")
        again.toRequest()
        again.settled()
        assertTrue(again.request!!.rows.single().isChanged)
        host.agrees = false
        again.finish()
        again.settled()
        assertEquals(Stand.REQUEST, again.view.stand)
        host.agrees = true
        again.finish()
        again.settled()
        assertTrue("<age>34</age>" in host.finished!!.xml)
    }

    @Test
    fun `the language of the form changes under what is typed`() {
        val state = open(two)
        state.type("Rahima")
        state.speak("বাংলা (bn)")
        state.settled()
        assertEquals("আপনার নাম কী?", state.question.label?.plain)
        assertEquals(Answer.Text("Rahima"), state.question.answer)
        assertEquals(listOf("বাংলা (bn)"), host.languages)
    }

    @Test
    fun `discarding stops all saving`() {
        val state = open(two)
        state.type("Rahima")
        state.go()
        state.discard()
        until { host.hasLeft }
        assertTrue(host.isDiscarded)
        val saved = host.drafts.size
        assertTrue(wait { state.keep() })
        assertEquals(saved, host.drafts.size)
    }

    @Test
    fun `the record gets the name that the form gives it`() {
        val state = open(two.named("concat(/data/name, ' &amp; family')"))
        state.type("Rahima")
        state.go()
        saved(state)
        assertEquals("Rahima & family", state.recordName)
    }

    @Test
    fun `a form that cannot be read says so in words`() {
        val context = RuntimeEnvironment.getApplication()
        val refused = try {
            open(TestForm().ask("name", "A", "ক", rules = "relevant=\"nothing-like-this()\""))
            null
        } catch (e: FormException) {
            e
        }
        assertTrue("nothing-like-this" in context.openingProblem(refused!!))
    }
}
