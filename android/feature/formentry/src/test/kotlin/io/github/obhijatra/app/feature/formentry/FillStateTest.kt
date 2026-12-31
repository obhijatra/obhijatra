// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import android.os.Looper
import androidx.compose.material3.Text
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.AnswerFile
import io.github.obhijatra.app.engine.api.FormException
import io.github.obhijatra.app.engine.api.QuestionNode
import io.github.obhijatra.app.engine.api.RepeatNode
import io.github.obhijatra.app.engine.api.SavedRecord
import io.github.obhijatra.app.engine.api.SessionMode
import io.github.obhijatra.app.engine.api.SessionOptions
import java.time.Duration
import kotlinx.coroutines.CompletableDeferred
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows.shadowOf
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
        // The engine can be so quick that the first press is done before the second one comes.
        val gate = CompletableDeferred<Unit>()
        state.turn { gate.await() }
        state.next()
        state.next()
        gate.complete(Unit)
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
        host.failure = HostProblem("storage_full")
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
        // The answer names the new photo in a saved draft before the old photo goes.
        val photo = "/data/photo"
        assertEquals(listOf("keep 1 for $photo", "save 1", "keep 2 for $photo", "save 1", "drop"), host.steps)
    }

    private val photo = TestForm()
        .ask("photo", "Photo", "ছবি", "binary", "upload", attributes = "mediatype=\"image/*\"")
        .ask("name", "What is your name?", "আপনার নাম কী?")

    @Test
    fun `no draft is saved between a photo and the answer that names it`() {
        val state = open(photo)
        val stored = CompletableDeferred<Unit>()
        host.keeping = stored
        state.answers.giveFile(state.question, "image/jpeg", null, { byteArrayOf(7).inputStream() })
        until { host.drafts.isNotEmpty() }
        // On a slow phone this takes longer than a save waits.
        shadowOf(Looper.getMainLooper()).idleFor(Duration.ofSeconds(1))
        stored.complete(Unit)
        state.settled()
        assertEquals(listOf("keep 1 for /data/photo", "save 1"), host.steps)
    }

    private fun FillState.takePhoto(content: Int) {
        answers.giveFile(question, "image/jpeg", null, { byteArrayOf(content.toByte()).inputStream() })
        settled()
    }

    @Test
    fun `a photo that finds no room waits, and nobody leaves without it by accident`() {
        val state = open(photo)
        host.failure = HostProblem("storage_full")
        state.takePhoto(7)
        assertNull(state.question.answer)
        assertTrue(host.files.isEmpty())
        val waiting = state.answers.waitingFiles.single()
        assertEquals("storage_full", (waiting.failure as HostProblem).code)

        state.go()
        assertEquals("name", state.question.field)
        host.failure = HostProblem("storage_full")
        state.leave()
        until { state.arrival.at == At.Top && !state.isBusy && host.failure == null }
        assertFalse(host.hasLeft)
        assertEquals(1, state.answers.waitingFiles.size)

        // There is room again.
        state.leave()
        until { host.hasLeft }
        assertEquals(7, host.files.values.single().single().toInt())
        assertEquals(host.files.keys, host.drafts.last().files.map { it.name }.toSet())
        assertTrue(state.answers.waitingFiles.isEmpty())
    }

    @Test
    fun `a photo that cannot be read now is told to be missing, and the form goes on`() {
        val state = open(photo)
        host.isLocked = true
        show(state) {
            state.takePhoto(7)
            sees(R.string.fill_file_not_here)
        }
    }

    @Test
    fun `a form is not finished while a photo waits, unless the person goes on without it`() {
        val state = open(photo)
        host.failure = HostProblem("storage_full")
        state.takePhoto(7)
        state.goToEnd()
        state.settled()
        host.failure = HostProblem("storage_full")
        state.finish()
        state.settled()
        assertNull(host.finished)
        state.answers.forgetWaiting(state.answers.waitingFiles.single().question.id)
        state.finish()
        state.settled()
        assertTrue(host.finished!!.files.isEmpty())
    }

    @Test
    fun `a photo that was kept before the app ended finds its question again`() {
        val state = open(family)
        state.addMember("Rahima")
        state.takePhoto(7)
        // What was saved last before the answer named the photo.
        val draft = host.drafts.last { it.files.isEmpty() }
        val name = host.files.keys.single()
        val again = wait {
            val arrived = ArrivedFile("/data/member[1]/photo", AnswerFile(name, "image/jpeg", 1))
            FillState.open(family.load(host::formFile), host, scope, SessionOptions(draft = draft), arrived = arrived)
        }
        again.settled()
        assertEquals(draft.at, "/data/member[1]/photo")
        assertEquals(name, (again.question.answer as Answer.File).file.name)
        assertTrue(wait { again.keep() })
        assertEquals(listOf(name), host.drafts.last().files.map { it.name })

        // The question may be gone, if ever the form was replaced by another of its name.
        val nowhere = ArrivedFile("/data/nothing", AnswerFile(name, "image/jpeg", 1))
        val other = wait {
            FillState.open(two.load(host::formFile), host, scope, SessionOptions(), arrived = nowhere)
        }
        assertFalse(other.hasAnswers)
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
