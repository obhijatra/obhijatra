// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.FormSession
import io.github.obhijatra.app.engine.api.RepeatNode
import io.github.obhijatra.app.engine.api.SessionOptions
import io.github.obhijatra.app.engine.javarosa.SmallForm.bind
import io.github.obhijatra.app.engine.javarosa.SmallForm.input
import io.github.obhijatra.app.engine.javarosa.SmallForm.repeat
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** Choices whose words show an answer show the answer of the entry that they are offered in. */
class ChoiceWordsTest {
    private val use = "<select1 ref=\"/data/person/cow/use\"><label>use</label>" +
        "<itemset nodeset=\"instance('uses')/root/item\"><value ref=\"name\"/>" +
        "<label ref=\"jr:itext(itextId)\"/></itemset></select1>"
    private val milk = "Milk of <output value=\"/data/person/cow/tag\"/> for <output value=\"/data/person/name\"/>"
    private val texts = "<itext><translation lang=\"default\" default=\"true()\">" +
        "<text id=\"milk\"><value>$milk</value></text><text id=\"sale\"><value>For sale</value></text>" +
        "</translation></itext>"
    private val uses = "<instance id=\"uses\"><root><item><itextId>milk</itextId><name>milk</name></item>" +
        "<item><itextId>sale</itextId><name>sale</name></item></root></instance>"
    private val cow = "<tag/><use/><said/></cow>"
    private val form = SmallForm.xml(
        "<person jr:template=\"\"><name/><cow jr:template=\"\">$cow<cow>$cow</person>" +
            "<person><name/><cow>$cow</person>",
        repeat("person", input("person/name") + repeat("person/cow", input("person/cow/tag") + use)),
        bind("person/cow/said", "type=\"string\" calculate=\"jr:choice-name(../use, '../use')\""),
        texts + uses
    )

    private suspend fun FormSession.words(path: String) = question(path).choices.map { it.label.plain }

    private suspend fun FormSession.add(path: String) = addEntry((find(path) as RepeatNode).id)

    @Test
    fun alsoInARepeatWithinARepeatAndAfterAnEntryIsTakenOut() = runBlocking<Unit> {
        SmallForm.load(form).open().use { session ->
            session.answer("/data/person[1]/name", Answer.Text("Mina"))
            session.add("/data/person")
            session.answer("/data/person[2]/name", Answer.Text("Raju"))
            session.answer("/data/person[2]/cow[1]/tag", Answer.Text("7"))
            session.add("/data/person[2]/cow")
            session.answer("/data/person[2]/cow[2]/tag", Answer.Text("8"))
            assertEquals(listOf("Milk of 7 for Raju", "For sale"), session.words("/data/person[2]/cow[1]/use"))
            assertEquals(listOf("Milk of 8 for Raju", "For sale"), session.words("/data/person[2]/cow[2]/use"))
            session.answer("/data/person[2]/cow[2]/use", Answer.One("milk"))
            session.removeEntry((session.find("/data/person") as RepeatNode).entries[0].id)
            assertEquals(listOf("Milk of 8 for Raju", "For sale"), session.words("/data/person[1]/cow[2]/use"))
            val xml = session.finished().xml
            assertTrue(xml, "<said>Milk of 8 for Raju</said>" in xml)
            session.answer("/data/person[1]/name", Answer.Text("Rina"))
            assertEquals(listOf("Milk of 7 for Rina", "For sale"), session.words("/data/person[1]/cow[1]/use"))
        }
    }

    private val names = mapOf(
        "English" to listOf("Rice", "Jute", "How much <output value=\"../said\"/>?", "Hello"),
        "Bangla" to listOf("ধান", "পাট", "<output value=\"../said\"/> কত?", "নমস্কার")
    )

    /** Fields with a crop, its name in the language of the interview, and all names together. */
    private val fields = SmallForm.xml(
        "<field><crop/><said/><much/></field><all/><hello/>",
        repeat(
            "field",
            "<select1 ref=\"/data/field/crop\"><label>crop</label>" +
                listOf("rice", "jute").joinToString("") {
                    "<item><label ref=\"jr:itext('$it')\"/><value>$it</value></item>"
                } + "</select1>" + input("field/said") +
                "<input ref=\"/data/field/much\"><label ref=\"jr:itext('/data/field/much:label')\"/></input>"
        ),
        bind("field/said", "type=\"string\" calculate=\"jr:choice-name(../crop, '../crop')\"") +
            bind("all", "type=\"string\" calculate=\"join(', ', /data/field/said)\"") +
            bind("hello", "type=\"string\" calculate=\"jr:itext('hello')\""),
        names.entries.joinToString("", "<itext>", "</itext>") { (language, words) ->
            listOf("rice", "jute", "/data/field/much:label", "hello").zip(words).joinToString(
                "",
                "<translation lang=\"$language\">",
                "</translation>"
            ) { (id, text) -> "<text id=\"$id\"><value>$text</value></text>" }
        }
    )

    private suspend fun FormSession.recorded() =
        Regex("<(?:said|all|hello)>([^<]*)").findAll(finished().xml).map { it.groupValues[1] }.toList()

    @Test
    fun theyFollowTheLanguageAlsoWhereTheFormHasWorkedThemOut() = runBlocking<Unit> {
        val form = SmallForm.load(fields)
        form.open().use { session ->
            session.answer("/data/field[1]/crop", Answer.One("rice"))
            session.add("/data/field")
            session.answer("/data/field[2]/crop", Answer.One("jute"))
            session.setLanguage("Bangla")
            assertEquals("ধান কত?", session.question("/data/field[1]/much").label?.plain)
            val draft = session.save()
            val inBangla = listOf("ধান", "পাট", "ধান, পাট", "নমস্কার")
            assertEquals(inBangla, session.recorded())
            form.open(SessionOptions(draft = draft)).use { assertEquals(inBangla, it.recorded()) }
            session.setLanguage("English")
            assertEquals(listOf("Rice", "Jute", "Rice, Jute", "Hello"), session.recorded())
        }
    }

    @Test
    fun whatThePersonHasPutRightStaysAsItIsInEveryLanguage() = runBlocking<Unit> {
        SmallForm.load(fields).open().use { session ->
            session.answer("/data/field[1]/crop", Answer.One("rice"))
            session.answer("/data/field[1]/said", Answer.Text("Aman rice"))
            session.setLanguage("Bangla")
            assertEquals(listOf("Aman rice", "Aman rice", "নমস্কার"), session.recorded())
        }
    }
}
