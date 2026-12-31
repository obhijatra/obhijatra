// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.FormDefinition
import io.github.obhijatra.app.engine.api.FormSession
import io.github.obhijatra.app.engine.api.RepeatNode
import io.github.obhijatra.app.engine.api.SavedRecord
import io.github.obhijatra.app.engine.api.SessionMode
import io.github.obhijatra.app.engine.api.SessionOptions
import io.github.obhijatra.app.engine.javarosa.SmallForm.bind
import io.github.obhijatra.app.engine.javarosa.SmallForm.input
import io.github.obhijatra.app.engine.javarosa.SmallForm.repeat
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * A finished record that is corrected. It has less in it than a draft: nothing of what did not apply. Between two
 * answers the app can be closed, so everything here also goes through drafts.
 */
class CorrectionsTest {
    private var session: FormSession? = null
    private val now get() = checkNotNull(session)

    private suspend fun FormDefinition.start(options: SessionOptions = SessionOptions()) {
        session?.close()
        session = open(options)
    }

    private suspend fun FormDefinition.correct(xml: String) =
        start(SessionOptions(SessionMode.EDIT, record = SavedRecord(xml)))

    /** Closes the app and opens it again, several times over. */
    private suspend fun FormDefinition.again() =
        repeat(2) { start(SessionOptions(SessionMode.EDIT, draft = now.save())) }

    private suspend fun words(path: String, text: String) = now.answer(path, Answer.Text(text))

    private suspend fun number(path: String, value: Int) = now.answer(path, Answer.Number(value.toDouble()))

    private suspend fun rank(path: String, order: String) = now.answer(path, Answer.Several(order.split(' ')))

    private suspend fun entries(path: String) = (now.find(path) as RepeatNode).entries.size

    private fun rowId(place: String) = "<bind nodeset=\"/data/$place/@id\" type=\"string\"/>"

    private fun newId(place: String, event: String) =
        "<setvalue ref=\"/data/$place/@id\" event=\"$event\" value=\"uuid()\"/>"

    /** The empty entry, which stands before the first one as the converter writes a form. */
    private fun empty(name: String, inside: String) = "<$name jr:template=\"\">$inside</$name>"

    /** A household that can refuse; its people make rows of a list, and each can have jobs with rows of their own. */
    private fun visits(): String {
        val jobs = "<group ref=\"/data/home/person/work\"><label>work</label>" +
            repeat("home/person/work/job", input("home/person/work/job/what") + newId(JOB, "odk-new-repeat")) +
            "</group>"
        val people = repeat("home/person", input("home/person/name") + jobs + newId(PERSON, "odk-new-repeat"))
        val animals = repeat("home/animal", input("home/animal/kind"), "jr:count=\"/data/home/animals\"")
        val person = { job: String -> "<name/><work>$job</work><row id=\"\"/>" }
        val job = "<job><what/><row id=\"\"/></job>"
        return SmallForm.xml(
            "<consent/><home><animals/>" + empty("person", person(empty("job", "<what/><row id=\"\"/>") + job)) +
                "<person>${person(job)}</person>" + empty("animal", "<kind/>") + "<animal><kind/></animal></home>",
            input("consent") + "<group ref=\"/data/home\"><label>home</label>" + input("home/animals") + people +
                animals + "</group>",
            bind("home", "relevant=\"/data/consent = 'yes'\"") + bind("home/animals", "type=\"int\"") +
                bind("home/person/work", "relevant=\"../name != 'Kid'\"") + rowId(PERSON) + rowId(JOB) +
                newId(PERSON, "odk-instance-first-load") + newId(JOB, "odk-instance-first-load") +
                "<setvalue ref=\"/data/home/animal/kind\" event=\"odk-instance-first-load odk-new-repeat\"" +
                " value=\"'cow'\"/>"
        )
    }

    private fun idsIn(xml: String): List<String> = ID.findAll(xml).map { it.groupValues[1] }.toList()

    @Test
    fun theFirstEntriesHaveIdsThatStayFromDraftToDraft() = runBlocking<Unit> {
        val form = SmallForm.load(visits())
        form.start()
        words("consent", "no")
        form.correct(now.finished().xml)
        assertFalse("nothing of what does not apply is sent", "<home>" in now.finished().xml)
        form.again()
        words("consent", "yes")
        words("/data/home/person[1]/name", "Asha")
        val first = idsIn(now.finished().xml)
        assertEquals("the person and the job", 2, first.size)
        assertEquals(2, first.toSet().size)
        assertTrue(first.toString(), first.all { it.length == ID_LENGTH })
        form.again()
        words("consent", "no")
        form.again()
        words("consent", "yes")
        assertEquals("Asha", now.question("/data/home/person[1]/name").written)
        assertEquals(first, idsIn(now.finished().xml))
    }

    @Test
    fun whatTheRecordHadKeepsItsIds() = runBlocking<Unit> {
        val form = SmallForm.load(visits())
        form.start()
        words("consent", "yes")
        words("/data/home/person[1]/name", "Kid")
        now.addEntry((now.find("/data/home/person") as RepeatNode).id)
        words("/data/home/person[2]/name", "Babul")
        val finished = now.finished().xml
        assertEquals(finished, 3, idsIn(finished).size)
        val (kid, job, babul) = idsIn(finished)
        form.correct(finished)
        form.again()
        assertEquals(listOf(kid, job, babul), idsIn(now.finished().xml))
        // Only the group within the first entry was left out of the record.
        words("/data/home/person[1]/name", "Asha")
        val ids = idsIn(now.finished().xml)
        assertEquals(listOf(kid, job, babul), ids - ids[0])
        assertEquals(ID_LENGTH, ids[0].length)
    }

    /** They are made when their number applies, like those of a new record, so each has its first answers. */
    @Test
    fun entriesThatFollowANumberAreAllMadeAlike() = runBlocking<Unit> {
        val form = SmallForm.load(visits())
        form.start()
        words("consent", "no")
        form.correct(now.finished().xml)
        assertEquals(0, entries("/data/home/animal"))
        words("consent", "yes")
        number("/data/home/animals", 2)
        val kinds = (1..2).map { now.question("/data/home/animal[$it]/kind").written }
        assertEquals(listOf("cow", "cow"), kinds)
        words("/data/home/animal[2]/kind", "goat")
        number("/data/home/animals", 1)
        form.again()
        val record = now.finished().xml
        assertFalse("goat" in record)
        number("/data/home/animals", 2)
        assertEquals("goat", now.question("/data/home/animal[2]/kind").written)
        // Whoever corrects the record anew has only what was sent.
        form.correct(record)
        number("/data/home/animals", 2)
        assertEquals("cow", now.question("/data/home/animal[2]/kind").written)
    }

    /** Visits as many as a number says, each with a ranking of what the village needs. */
    private suspend fun ranked(): FormDefinition {
        val needs = mapOf("pond" to "water school clinic", "road" to "light water").flatMap { (village, needs) ->
            needs.split(' ').map { "<item><name>$it</name><village>$village</village></item>" }
        }.joinToString("")
        val rank = "<odk:rank ref=\"/data/visit/needs\"><label>needs</label><itemset" +
            " nodeset=\"instance('n')/root/item[village = /data/village]\"><value ref=\"name\"/><label ref=\"name\"/>" +
            "</itemset></odk:rank>"
        return SmallForm.load(
            SmallForm.xml(
                "<village/><n/><visit><needs/><said/></visit>",
                input("village") + input("n") + repeat("visit", rank + input("visit/said"), "jr:count=\"/data/n\""),
                bind("n", "type=\"int\"") + bind("visit/needs", "type=\"odk:rank\" required=\"true()\"") +
                    bind("visit/said", "type=\"string\" relevant=\"../needs != ''\""),
                "<instance id=\"n\"><root>$needs</root></instance>"
            )
        )
    }

    private suspend fun FormDefinition.rankedRecord(): String {
        start()
        words("village", "pond")
        number("n", 2)
        rank("/data/visit[1]/needs", "school water clinic")
        rank("/data/visit[2]/needs", "clinic water school")
        words("/data/visit[2]/said", "soon")
        return now.finished().xml
    }

    @Test
    fun aRankingInAnEntryThatWasSetAsideComesBackWithIt() = runBlocking<Unit> {
        val form = ranked()
        form.correct(form.rankedRecord())
        number("n", 1)
        form.again()
        assertEquals("school water clinic", now.question("/data/visit[1]/needs").written)
        number("n", 2)
        form.again()
        assertEquals("clinic water school", now.question("/data/visit[2]/needs").written)
        assertEquals("soon", now.question("/data/visit[2]/said").written)
    }

    @Test
    fun andIsAskedAgainWhenItsListIsAnotherByThen() = runBlocking<Unit> {
        val form = ranked()
        for (closes in listOf(false, true)) {
            form.correct(form.rankedRecord())
            number("n", 1)
            if (closes) form.again()
            words("village", "road")
            if (closes) form.again()
            assertNull(now.question("/data/visit[1]/needs").written)
            number("n", 2)
            val question = now.question("/data/visit[2]/needs")
            assertNull(question.written)
            assertEquals(listOf("light" to false, "water" to false), question.choices.map { it.value to it.isGone })
            assertEquals(2, now.problems().size)
            // Nobody gave the answer that depends on it up: it waits, as every answer that does not apply.
            rank("/data/visit[2]/needs", "water light")
            assertEquals("soon", now.question("/data/visit[2]/said").written)
        }
    }

    @Test
    fun aRankingIsWrittenAsItWasWhenOnlyOtherAnswersAreCorrected() = runBlocking<Unit> {
        val form = ranked()
        val record = form.rankedRecord()
        form.correct(record)
        form.again()
        words("/data/visit[1]/said", "never")
        form.again()
        val xml = now.finished().xml
        for (needs in listOf("school water clinic", "clinic water school")) {
            assertTrue(xml, "<needs>$needs</needs>" in xml)
        }
        val old = checkNotNull(Regex("<instanceID>(.*?)</instanceID>").find(record)).groupValues[1]
        assertTrue("it takes the place of the first one", "<deprecatedID>$old</deprecatedID>" in xml)
    }

    private companion object {
        const val PERSON = "home/person/row"
        const val JOB = "home/person/work/job/row"
        const val ID_LENGTH = 36
        val ID = Regex("<row id=\"([^\"]*)\"")
    }
}
