// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.AnswerFile
import io.github.obhijatra.app.engine.api.Draft
import io.github.obhijatra.app.engine.api.FormDefinition
import io.github.obhijatra.app.engine.api.FormFiles
import io.github.obhijatra.app.engine.api.FormSession
import io.github.obhijatra.app.engine.api.RepeatNode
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

/** Entries that go because a number goes down stay with the draft, however often it is closed in between. */
class EntriesAsideTest {
    private var session: FormSession? = null
    private val now get() = checkNotNull(session)

    private suspend fun FormDefinition.start(draft: Draft? = null) {
        session?.close()
        session = open(SessionOptions(draft = draft))
    }

    private suspend fun FormDefinition.again(): Draft = now.save().also { start(it) }

    private suspend fun number(path: String, value: Int) = now.answer(path, Answer.Number(value.toDouble()))

    private suspend fun words(path: String, text: String) = now.answer(path, Answer.Text(text))

    private suspend fun aside(path: String) = (now.find(path) as RepeatNode).setAside

    @Test
    fun theirFilesAndTheirOwnEntriesStayToo() = runBlocking<Unit> {
        val cows = repeat("hh/cow", input("hh/cow/tag"), "jr:count=\"/data/hh/cows\"")
        val form = SmallForm.load(
            SmallForm.xml(
                "<hh><cows/><cow><tag/></cow></hh><n/><p><photo/></p>",
                repeat("hh", input("hh/cows") + cows) + input("n") +
                    repeat("p", photo("p/photo"), "jr:count=\"/data/n\""),
                bind("n", "type=\"int\"") + bind("hh/cows", "type=\"int\"") + bind("p/photo", "type=\"binary\"")
            )
        )
        form.start()
        now.addEntry((now.find("/data/hh") as RepeatNode).id)
        number("/data/hh[2]/cows", 3)
        words("/data/hh[2]/cow[3]/tag", "<7> & more")
        number("n", 1)
        val photo = AnswerFile(now.newFileName("image/jpeg"), "image/jpeg", size = 1)
        now.answer("/data/p[1]/photo", Answer.File(photo))
        number("/data/hh[2]/cows", 1)
        number("n", 0)
        assertEquals(listOf(photo), form.again().files)
        assertEquals(1 to 1, aside("/data/hh[2]/cow") to aside("/data/p"))
        val record = now.finished()
        assertEquals(emptyList<AnswerFile>(), record.files)
        assertFalse(record.xml, "more" in record.xml || "aside" in record.xml)
        // The first household goes; the second is the first now, with what was set aside in it.
        now.removeEntry((now.find("/data/hh") as RepeatNode).entries[0].id)
        assertEquals(listOf(photo), form.again().files)
        number("/data/hh[1]/cows", 3)
        number("n", 1)
        assertEquals("<7> & more", now.question("/data/hh[1]/cow[3]/tag").written)
        assertEquals(Answer.File(photo), now.question("/data/p[1]/photo").answer)
    }

    @Test
    fun whatIsWithinAnEntryThatWasSetAsideStaysWithIt() = runBlocking<Unit> {
        val children = repeat("hh/child", input("hh/child/name"), "jr:count=\"/data/hh/children\"")
        val form = SmallForm.load(
            SmallForm.xml(
                "<n/><hh><children/><child><name/></child></hh>",
                input("n") + repeat("hh", input("hh/children") + children, "jr:count=\"/data/n\""),
                bind("n", "type=\"int\"") + bind("hh/children", "type=\"int\"")
            )
        )
        form.start()
        number("n", 2)
        number("/data/hh[2]/children", 3)
        for (i in 1..3) words("/data/hh[2]/child[$i]/name", "Child $i")
        number("/data/hh[2]/children", 1)
        number("n", 0)
        repeat(3) { form.again() }
        number("n", 2)
        repeat(2) { form.again() }
        assertEquals("Child 1", now.question("/data/hh[2]/child[1]/name").written)
        assertEquals(2, aside("/data/hh[2]/child"))
        number("/data/hh[2]/children", 3)
        assertEquals("Child 3", now.question("/data/hh[2]/child[3]/name").written)
        assertEquals(0, aside("/data/hh[2]/child"))
        assertEquals("only as answers of the entry", 1, now.save().xml.split("Child 3").size - 1)
    }

    /** Households whose number of children says 0 have one set aside: the first that the form gives each. */
    @Test
    fun theyBelongToTheirHouseholdAlsoWhenThatHasAnotherPlaceMeanwhile() = runBlocking<Unit> {
        val children = repeat(
            "hh/child",
            input("hh/child/name", "Child of <output value=\"../../head\"/>") + input("hh/child/age"),
            "jr:count=\"/data/hh/n\""
        )
        val form = SmallForm.load(
            SmallForm.xml(
                "<hh><head/><n/><child><name/><age/><of/></child></hh><years/>",
                repeat("hh", input("hh/head") + input("hh/n") + children),
                bind("hh/n", "type=\"int\"") + bind("hh/child/age", "type=\"int\" constraint=\". &lt; 18\"") +
                    bind("hh/child/of", "type=\"string\" calculate=\"concat(../../head, ' ', ../name)\"") +
                    bind("years", "type=\"string\" calculate=\"sum(/data/hh/child/age)\"")
            )
        )

        suspend fun children(household: Int, vararg ages: Int) {
            number("/data/hh[$household]/n", ages.size)
            for ((i, age) in ages.withIndex()) {
                words("/data/hh[$household]/child[${i + 1}]/name", "$age")
                number("/data/hh[$household]/child[${i + 1}]/age", age)
            }
        }

        suspend fun households() = (now.find("/data/hh") as RepeatNode)

        suspend fun recorded() = Regex("<(?:of|years)>([^<]*)").findAll(now.finished().xml).map { it.groupValues[1] }
        form.start()
        for ((i, head) in listOf("Ali", "Bina", "Chandra", "Dulal").withIndex()) {
            if (i > 0) now.addEntry(households().id)
            words("/data/hh[${i + 1}]/head", head)
            children(i + 1)
        }
        children(4, 9, 11)
        number("/data/hh[4]/n", 1)
        now.removeEntry(households().entries[1].id)
        children(2, 7)
        assertEquals("Child of Chandra", now.question("/data/hh[2]/child[1]/name").label?.plain)
        assertEquals(listOf("Chandra 7", "Dulal 9", "16"), recorded().toList())
        number("/data/hh[3]/n", 2)
        assertEquals(listOf("Chandra 7", "Dulal 9", "Dulal 11", "27"), recorded().toList())
        // Also when a household is put in before them.
        now.addEntry(households().id, after = households().entries[0].id)
        words("/data/hh[2]/head", "Eva")
        children(1, 5)
        assertEquals(listOf("Ali 5", "Chandra 7", "Dulal 9", "Dulal 11", "32"), recorded().toList())
    }

    @Test
    fun totalsAndNumbersOfEntriesLeaveThemOut() = runBlocking<Unit> {
        val form = SmallForm.load(
            SmallForm.xml(
                "<n/><p><age/><nr/></p><total/><many/>",
                input("n") + repeat("p", input("p/age"), "jr:count=\"/data/n\""),
                bind("n", "type=\"int\"") + bind("p/age", "type=\"int\"") +
                    bind("p/nr", "type=\"string\" calculate=\"position(..)\"") +
                    bind("total", "type=\"string\" calculate=\"sum(/data/p/age)\"") +
                    bind("many", "type=\"string\" calculate=\"count(/data/p)\"")
            )
        )
        form.start()
        number("n", 3)
        for (i in 1..3) number("/data/p[$i]/age", 10 * i)
        number("n", 1)
        form.again()
        assertTrue("<total>10</total><many>1</many>" in now.finished().xml)
        number("n", 3)
        val xml = now.finished().xml
        assertTrue(xml, "<age>30</age><nr>3</nr></p><total>60</total><many>3</many>" in xml)
    }

    @Test
    fun aChoiceThatLeftItsListMeanwhileComesBackWithTheEntry() = runBlocking<Unit> {
        val by = "<select1 ref=\"/data/visit/by\"><label>by</label><itemset nodeset=\"instance('who')/root/item\">" +
            "<value ref=\"name\"/><label ref=\"label\"/></itemset></select1>"
        val form = SmallForm.xml(
            "<n/><visit><by/><called/></visit>",
            input("n") + repeat("visit", by, "jr:count=\"/data/n\""),
            bind("n", "type=\"int\"") +
                bind("visit/called", "type=\"string\" calculate=\"jr:choice-name(../by, '../by')\""),
            "<instance id=\"who\" src=\"jr://file-csv/who.csv\"/>"
        )

        suspend fun load(rows: String) = SmallForm.load(form, FormFiles { "name,label\n$rows".byteInputStream() })
        load("a,Asha\nb,Bijoy").start()
        number("n", 2)
        now.answer("/data/visit[1]/by", Answer.One("b"))
        now.answer("/data/visit[2]/by", Answer.One("a"))
        number("n", 1)
        val draft = now.save()
        load("b,Bijoy").start(draft)
        number("n", 2)
        val question = now.question("/data/visit[2]/by")
        assertEquals("a", question.written)
        assertEquals(listOf("b" to false, "a" to true), question.choices.map { it.value to it.isGone })
        assertTrue("<by>a</by><called>a</called>" in now.finished().xml)
    }

    @Test
    fun anAnswerThatAnotherAnswerRulesOutMeanwhileGoesAlsoInADraft() = runBlocking<Unit> {
        val select = "<select1 ref=\"/data/visit/house\"><label>house</label>" +
            "<itemset nodeset=\"instance('h')/root/item[village = /data/village]\">" +
            "<value ref=\"name\"/><label ref=\"label\"/></itemset></select1>"
        val rows = listOf("h1" to "Pond, 1+1 & more", "h2" to "Road").joinToString("") { (name, village) ->
            "<item><name>$name</name><label>$name</label><village>${village.replace("&", "&amp;")}</village></item>"
        }
        val form = SmallForm.load(
            SmallForm.xml(
                "<village/><n/><visit><house/></visit>",
                input("village") + input("n") + repeat("visit", select, "jr:count=\"/data/n\""),
                bind("n", "type=\"int\""),
                "<instance id=\"h\"><root>$rows</root></instance>"
            )
        )
        // The other village is chosen before the draft is saved, or in the draft, or not at all.
        for ((before, after) in listOf(true to false, false to true, false to false)) {
            form.start()
            words("village", "Pond, 1+1 & more")
            number("n", 1)
            now.answer("/data/visit[1]/house", Answer.One("h1"))
            number("n", 0)
            if (before) words("village", "Road")
            repeat(2) { form.again() }
            if (after) words("village", "Road")
            number("n", 1)
            val question = now.question("/data/visit[1]/house")
            assertEquals(if (before || after) null else "h1", question.written)
            assertFalse(question.choices.any { it.isGone })
        }
    }

    @Test
    fun aDraftOpensAgainWhenAnEntryCameBackWithoutAnAnswerFromAList() = runBlocking<Unit> {
        val select = { name: String, filter: String ->
            "<select1 ref=\"/data/$name\"><label>$name</label><itemset nodeset=\"instance('h')/root/item$filter\">" +
                "<value ref=\"name\"/><label ref=\"name\"/></itemset></select1>"
        }
        val form = SmallForm.load(
            SmallForm.xml(
                "<village/><head/><n/><p><of/><note/></p>",
                input("village") + select("head", "") + input("n") + repeat(
                    "p",
                    select("p/of", "[village = /data/village]") + input("p/note"),
                    "jr:count=\"/data/n\""
                ),
                bind("n", "type=\"int\"") + bind("p/of", "type=\"string\" calculate=\"/data/head\""),
                "<instance id=\"h\"><root><item><name>h1</name><village>Pond</village></item></root></instance>"
            )
        )
        form.start()
        words("village", "Pond")
        now.answer("head", Answer.One("h1"))
        number("n", 1)
        words("/data/p[1]/note", "precious")
        number("n", 0)
        now.answer("head", null)
        number("n", 1)
        form.again()
        assertEquals("precious", now.question("/data/p[1]/note").written)
    }

    @Test
    fun aDraftOpensHoweverManyEntriesItHolds() = runBlocking<Unit> {
        val cows = repeat("hh/cow", input("hh/cow/tag"), "jr:count=\"/data/hh/cows\"")
        val form = SmallForm.load(
            SmallForm.xml(
                "<n/><hh><cows/><cow><tag/></cow></hh><m/><p><q/></p>",
                input("n") + repeat("hh", input("hh/cows") + cows, "jr:count=\"/data/n\"") + input("m") +
                    repeat("p", input("p/q"), "jr:count=\"/data/m\""),
                bind("n", "type=\"int\"") + bind("hh/cows", "type=\"int\"") + bind("m", "type=\"int\"")
            )
        )
        form.start()
        number("n", 10)
        for (i in 1..10) number("/data/hh[$i]/cows", 900)
        number("n", 5)
        number("m", 1000)
        form.again()
        number("n", 10)
        form.again()
        assertEquals(900, (now.find("/data/hh[10]/cow") as RepeatNode).entries.size)
        assertEquals(1000, (now.find("/data/p") as RepeatNode).entries.size)
    }

    @Test
    fun aFieldOfTheFormMayBeCalledTheSame() = runBlocking<Unit> {
        val form = SmallForm.load(
            SmallForm.xml(
                "<aside/><n/><p><aside/></p>",
                input("aside") + input("n") + repeat("p", input("p/aside"), "jr:count=\"/data/n\""),
                bind("n", "type=\"int\"")
            )
        )
        form.start()
        words("aside", "top")
        number("n", 1)
        words("/data/p[1]/aside", "inside")
        number("n", 0)
        form.again()
        assertEquals("top", now.question("aside").written)
        number("n", 1)
        assertEquals("inside", now.question("/data/p[1]/aside").written)
    }
}
