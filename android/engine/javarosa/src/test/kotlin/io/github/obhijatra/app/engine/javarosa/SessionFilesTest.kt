// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.AnswerFile
import io.github.obhijatra.app.engine.api.FileOrigin
import io.github.obhijatra.app.engine.api.FormErrorCode
import io.github.obhijatra.app.engine.api.FormSession
import io.github.obhijatra.app.engine.api.RepeatNode
import io.github.obhijatra.app.engine.api.SavedRecord
import io.github.obhijatra.app.engine.api.SessionMode
import io.github.obhijatra.app.engine.api.SessionOptions
import io.github.obhijatra.app.engine.javarosa.SmallForm.bind
import io.github.obhijatra.app.engine.javarosa.SmallForm.input
import io.github.obhijatra.app.engine.javarosa.SmallForm.photo
import io.github.obhijatra.app.engine.javarosa.SmallForm.repeat
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** Photos and other files of a record, and entries that are taken out and put back with them. */
class SessionFilesTest {
    private val house = SmallForm.xml("<name/><photo/>", input("name") + photo("photo"))

    private suspend fun FormSession.take(path: String, size: Long = 1): AnswerFile {
        val file = AnswerFile(newFileName("image/jpeg", "My house, Asha.JPG"), "image/jpeg", size)
        answer(path, Answer.File(file))
        return file
    }

    @Test
    fun aFileGoesWithTheDraftAndTheRecordUnderANameMadeHere() = runBlocking<Unit> {
        val form = SmallForm.load(house)
        val (file, draft) = form.open().use { session ->
            session.take("photo")
            session.take("photo", size = 6) to session.save()
        }
        assertTrue(file.name, Regex("""\d+-[a-z0-9]+\.jpg""").matches(file.name))
        assertEquals(listOf(file), draft.files)
        form.open(SessionOptions(draft = draft)).use { session ->
            assertEquals(Answer.File(file), session.question("photo").answer)
            val record = session.finished()
            assertEquals(listOf(file), record.files)
            assertEquals(emptyList<String>(), record.missingFiles)
            assertTrue("<photo>${file.name}</photo>" in record.xml)
        }
    }

    @Test
    fun aFileStaysInTheDraftWhileItsQuestionDoesNotApplyAndOutOfTheRecord() = runBlocking<Unit> {
        val rule = bind("photo", "type=\"binary\" relevant=\"/data/name = ''\"")
        val xml = SmallForm.xml("<name/><photo/>", input("name") + photo("photo"), rule)
        SmallForm.load(xml).open().use { session ->
            session.take("photo")
            session.answer("name", Answer.Text("Asha"))
            assertEquals(1, session.save().files.size)
            assertEquals(emptyList<AnswerFile>(), session.finished().files)
        }
    }

    @Test
    fun filesThatThisPhoneDoesNotHaveAreNamed() = runBlocking<Unit> {
        val record = SavedRecord(
            "<data id=\"test\"><name>A</name><photo>roof.jpg</photo><meta><instanceID>uuid:1</instanceID></meta></data>"
        )
        SmallForm.load(house).open(SessionOptions(mode = SessionMode.EDIT, record = record)).use { session ->
            val answer = session.question("photo").answer as Answer.File
            assertEquals(AnswerFile("roof.jpg", "image/jpeg", 0, FileOrigin.ELSEWHERE), answer.file)
            assertEquals(listOf("roof.jpg"), session.finished().missingFiles)
        }
    }

    @Test
    fun aFileCanBePutInAFieldThatNoQuestionAsksFor() = runBlocking<Unit> {
        val xml = SmallForm.xml("<name/><sound/>", input("name"), bind("sound", "type=\"binary\""))
        val form = SmallForm.load(xml)
        val sound = AnswerFile("sound.m4a", "audio/mp4", 9)
        val draft = form.open().use { session ->
            session.attach("sound", sound)
            val tries = listOf("name" to "a.txt", "nothing" to "a.txt", "sound" to "../a.m4a")
            val codes = tries.map { (field, name) ->
                refusal { session.attach(field, AnswerFile(name, "text/plain", 1)) }.code
            }
            val unknown = FormErrorCode.FIELD_UNKNOWN
            assertEquals(listOf(unknown, unknown, FormErrorCode.ANSWER_INVALID), codes)
            session.save()
        }
        form.open(SessionOptions(draft = draft)).use { session ->
            val record = session.finished()
            assertEquals(listOf(sound), record.files)
            assertTrue("<sound>sound.m4a</sound>" in record.xml)
            session.attach("sound", null)
            assertEquals(emptyList<AnswerFile>(), session.finished().files)
        }
    }

    private val households = SmallForm.xml(
        "<hh><name/><photo/><cow><tag/></cow></hh>",
        repeat("hh", input("hh/name") + photo("hh/photo") + repeat("hh/cow", input("hh/cow/tag")))
    )

    private suspend fun FormSession.repeat(path: String): RepeatNode = find(path) as RepeatNode

    @Test
    fun anEntryComesBackWholeWhenTakingItOutIsUndone() = runBlocking<Unit> {
        SmallForm.load(households).open().use { session ->
            session.addEntry(session.repeat("/data/hh").id)
            session.answer("/data/hh[1]/name", Answer.Text("Asha"))
            session.answer("/data/hh[2]/name", Answer.Text("Babul"))
            session.take("/data/hh[1]/photo")
            session.addEntry(session.repeat("/data/hh[1]/cow").id)
            session.answer("/data/hh[1]/cow[2]/tag", Answer.Text("c2"))
            val whole = session.save()

            val removal = session.removeEntry(session.repeat("/data/hh").entries[0].id).removal
            val without = session.save()
            assertEquals(0, without.files.size)
            assertFalse("Asha" in without.xml)

            session.putBack(removal)
            assertEquals(whole.xml, session.save().xml)
            assertEquals(whole.files, session.save().files)
            assertEquals(FormErrorCode.FIELD_UNKNOWN, refusal { session.putBack(removal) }.code)
        }
    }

    @Test
    fun anEntryKeepsItsIdWhenAnEarlierOneGoes() = runBlocking<Unit> {
        SmallForm.load(households).open().use { session ->
            val second = session.addEntry(session.repeat("/data/hh").id).entry
            session.removeEntry(session.repeat("/data/hh").entries[0].id)
            val left = session.repeat("/data/hh").entries.single()
            assertEquals(second, left.id)
            assertEquals("/data/hh[1]", left.path)
            assertEquals(1, left.position)
        }
    }
}
