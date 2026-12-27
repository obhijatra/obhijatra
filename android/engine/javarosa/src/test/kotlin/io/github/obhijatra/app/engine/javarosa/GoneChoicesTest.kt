// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.Choice
import io.github.obhijatra.app.engine.api.Draft
import io.github.obhijatra.app.engine.api.FormDefinition
import io.github.obhijatra.app.engine.api.FormFiles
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
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** Answers whose choice has left the list since they were given: a list is renewed over night, a draft stays. */
class GoneChoicesTest {
    private val list = "<instance id=\"hh\" src=\"jr://file-csv/hh.csv\"/>"

    private fun select(name: String, filter: String = "", kind: String = "select1", label: String = "label"): String =
        "<$kind ref=\"/data/$name\"><label>$name</label>" +
            "<itemset nodeset=\"instance('hh')/root/item$filter\"><value ref=\"name\"/><label ref=\"$label\"/>" +
            "</itemset></$kind>"

    private suspend fun load(form: String, rows: String): FormDefinition = SmallForm.load(
        form,
        FormFiles { "name,label,village,status\n$rows".byteInputStream().takeIf { _ -> it == "hh.csv" } }
    )

    private fun again(draft: Draft) = SessionOptions(draft = draft)

    private fun told(choice: Choice) = choice.label.plain + if (choice.isGone) " (gone)" else ""

    private suspend fun FormSession.choices(path: String) = question(path).choices.map(::told)

    @Test
    fun aDraftKeepsItsAnswerWhenTheListIsRenewed() = runBlocking<Unit> {
        val form = SmallForm.xml("<who/>", select("who", "[status = 'open']"), model = list)
        val draft = load(form, "h1,One,,open\nh2,Two,,open").open().use { session ->
            session.answer("who", Answer.One("h1"))
            session.save()
        }
        val seen = listOf("h1,One,,visited\nh2,Two,,open", "h2,Two,,open", "h2,Two,,visited", "h1,Eins,,open").map {
            load(form, it).open(again(draft)).use { session ->
                listOf(session.question("who").written) + session.choices("who")
            }
        }
        val expected = listOf(
            listOf("h1", "Two", "One (gone)"),
            listOf("h1", "Two", "h1 (gone)"),
            listOf("h1", "h1 (gone)"),
            listOf("h1", "Eins")
        )
        assertEquals(expected, seen)
    }

    @Test
    fun itStaysFromDraftToDraftUntilThePersonTakesAnother() = runBlocking<Unit> {
        val form = SmallForm.xml("<who/>", select("who", "[status = 'open']"), model = list)
        var draft = load(form, "h1,One,,open").open().use { session ->
            session.answer("who", Answer.One("h1"))
            session.save()
        }
        val later = load(form, "h1,One,,visited\nh2,Two,,open")
        repeat(3) { draft = later.open(again(draft)).use { it.save() } }
        later.open(again(draft)).use { session ->
            session.answer("who", Answer.One("h2"))
            assertEquals(listOf("Two", "One (gone)"), session.choices("who"))
            session.answer("who", null)
            session.answer("who", Answer.One("h1"))
            assertTrue("<who>h1</who>" in session.finished().xml)
            session.answer("who", Answer.One("h2"))
            draft = session.save()
        }
        later.open(again(draft)).use { assertEquals(listOf("Two"), it.choices("who")) }
    }

    @Test
    fun severalChoicesAndAnOrderKeepTheirs() = runBlocking<Unit> {
        val rank = select("order", kind = "odk:rank")
        val form = SmallForm.xml(
            "<some/><order/>",
            select("some", kind = "select") + rank,
            bind("order", "type=\"odk:rank\""),
            list
        )
        val draft = load(form, "a,A,,\nb,B,,\nc,C,,").open().use { session ->
            session.answer("some", Answer.Several(listOf("a", "c")))
            session.answer("order", Answer.Several(listOf("c", "a", "b")))
            session.save()
        }
        load(form, "c,C,,\nb,B,,").open(again(draft)).use { session ->
            assertEquals(Answer.Several(listOf("a", "c")), session.question("some").answer)
            assertEquals("c a b", session.question("order").written)
            assertEquals(listOf("C", "B", "a (gone)"), session.choices("order"))
            session.answer("some", Answer.Several(listOf("b", "a")))
            session.answer("order", Answer.Several(listOf("a", "b", "c")))
            val xml = session.finished().xml
            assertTrue(xml, "<some>b a</some>" in xml && "<order>a b c</order>" in xml)
        }
    }

    @Test
    fun inARepeatOnlyTheEntryThatHoldsItOffersIt() = runBlocking<Unit> {
        val form = SmallForm.xml("<visit><by/></visit>", repeat("visit", select("visit/by")), model = list)
        val draft = load(form, "a,A,,\nb,B,,").open().use { session ->
            val visits = session.find("/data/visit") as RepeatNode
            session.addEntry(visits.id)
            session.answer("/data/visit[1]/by", Answer.One("a"))
            session.answer("/data/visit[2]/by", Answer.One("b"))
            session.save()
        }
        load(form, "b,B,,").open(again(draft)).use { session ->
            assertEquals(listOf("B", "a (gone)"), session.choices("/data/visit[1]/by"))
            assertEquals(listOf("B"), session.choices("/data/visit[2]/by"))
            val visits = session.find("/data/visit") as RepeatNode
            session.addEntry(visits.id, after = visits.entries[0].id)
            assertEquals(listOf("B"), session.choices("/data/visit[2]/by"))
            session.removeEntry(visits.entries[0].id).let { session.putBack(it.removal) }
            assertEquals("a", session.question("/data/visit[1]/by").written)
        }
    }

    @Test
    fun aFormWithOtherChoicesOfItsOwnKeepsTheAnswer() = runBlocking<Unit> {
        val body = "<select1 ref=\"/data/a\"><label>a</label><item><label>Ex</label><value>x</value></item></select1>" +
            "<select ref=\"/data/b\"><label>b</label><item><label>Ex</label><value>x</value></item></select>"
        val record = SavedRecord("<data id=\"test\"><a>old</a><b>x old</b><meta/></data>")
        val form = SmallForm.load(SmallForm.xml("<a/><b/>", body))
        for (mode in listOf(SessionMode.EDIT, SessionMode.VIEW)) {
            form.open(SessionOptions(mode, record = record)).use { session ->
                for (field in listOf("a", "b")) assertEquals(listOf("Ex", "old (gone)"), session.choices(field))
                assertTrue("<a>old</a><b>x old</b>" in session.finished().xml)
            }
        }
    }

    @Test
    fun aQuestionThatDidNotApplyKeepsItForWhenItDoes() = runBlocking<Unit> {
        val form = SmallForm.xml(
            "<village/><ask/><who/>",
            input("village") + input("ask") + select("who", "[village = /data/village and status = 'open']"),
            bind("who", "type=\"string\" relevant=\"/data/ask = 'yes'\""),
            list
        )
        val draft = load(form, "h1,One,pond,open").open().use { session ->
            session.answer("village", Answer.Text("pond"))
            session.answer("ask", Answer.Text("yes"))
            session.answer("who", Answer.One("h1"))
            session.answer("ask", Answer.Text("no"))
            session.save()
        }
        val later = load(form, "h1,One,pond,visited\nh2,Two,pond,open")
        later.open(again(draft)).use { session ->
            session.answer("ask", Answer.Text("yes"))
            assertEquals("h1", session.question("who").written)
            assertEquals(listOf("Two", "One (gone)"), session.choices("who"))
        }
        later.open(again(draft)).use { session ->
            // Now it leaves the list because of what the person says.
            session.answer("village", Answer.Text("road"))
            session.answer("ask", Answer.Text("yes"))
            assertNull(session.question("who").written)
            assertEquals(emptyList<String>(), session.choices("who"))
        }
    }

    @Test
    fun whatIsRuledOutWhileItsQuestionDoesNotApplyIsGoneWhenItDoes() = runBlocking<Unit> {
        val who = select("p/who", "[village = /data/village]")
        val form = load(
            SmallForm.xml(
                "<village/><n/><p><ask/><who/></p>",
                input("village") + input("n") + repeat("p", input("p/ask") + who, "jr:count=\"/data/n\""),
                bind("n", "type=\"int\"") + bind("p/who", "type=\"string\" relevant=\"../ask = 'yes'\""),
                list
            ),
            "h1,One,pond,\nh2,Two,road,"
        )
        val number = { value: Double -> Answer.Number(value) }
        val ways = listOf<suspend (FormSession) -> FormSession>(
            { it },
            { form.open(again(it.save())) },
            { session -> form.open(again(form.open(again(session.save())).save())) },
            { session -> session.also { for (n in listOf(0.0, 1.0)) it.answer("n", number(n)) } },
            { session ->
                session.answer("n", number(0.0))
                form.open(again(session.save())).also { it.answer("n", number(1.0)) }
            }
        )
        for ((at, way) in ways.withIndex()) {
            for ((village, expected) in listOf("road" to null, "pond" to "h1")) {
                val begun = form.open()
                begun.answer("village", Answer.Text("pond"))
                begun.answer("n", number(1.0))
                begun.answer("/data/p[1]/ask", Answer.Text("yes"))
                begun.answer("/data/p[1]/who", Answer.One("h1"))
                begun.answer("/data/p[1]/ask", Answer.Text("no"))
                begun.answer("village", Answer.Text("road"))
                begun.answer("village", Answer.Text(village))
                val session = way(begun)
                session.answer("/data/p[1]/ask", Answer.Text("yes"))
                assertEquals("way $at to $village", expected, session.question("/data/p[1]/who").written)
                assertEquals(false, session.question("/data/p[1]/who").choices.any { it.isGone })
                begun.close()
            }
        }
    }

    @Test
    fun onlyAnAnswerThatEveryChoiceHasToEqualRulesOneOut() = runBlocking<Unit> {
        val certain = listOf(
            "[village = /data/village]" to true,
            "[status = 'open' and (/data/village = village)]" to true,
            "[status = 'open'][village = current()/../village]" to true,
            "[village = /data/village or status = 'open']" to false,
            "[village != /data/village]" to false,
            "[selected(/data/village, village)]" to false,
            "[starts-with(village, /data/village)]" to false,
            "[village = concat(/data/village, '')]" to false
        )
        for ((filter, isCertain) in certain) {
            val form =
                SmallForm.xml("<village/><who/>", input("village") + select("who", filter), model = list)
            val record = SavedRecord("<data id=\"test\"><village>pond</village><who>h9</who><meta/></data>")
            load(form, "h1,One,pond,").open(SessionOptions(SessionMode.EDIT, record = record)).use { session ->
                assertEquals(filter, "h9", session.question("who").written)
                session.answer("village", Answer.Text("road"))
                assertEquals(filter, if (isCertain) null else "h9", session.question("who").written)
                session.answer("village", Answer.Text("pond"))
                assertTrue(filter, "h9 (gone)" in session.choices("who"))
            }
        }
    }

    @Test
    fun anEntryThatIsPutBackKeepsAnAnswerThatNothingRulesOutForCertain() = runBlocking<Unit> {
        val filter = "[selected(/data/villages, village)]"
        val form = SmallForm.xml(
            "<villages/><visit><who/><side/><next/></visit>",
            input("villages") + repeat(
                "visit",
                select("visit/who", filter) + input("visit/side") + select("visit/next", "[village = /data/villages]")
            ),
            model = list
        )
        load(form, "h1,One,pond,\nh2,Two,road,").open().use { session ->
            session.answer("villages", Answer.Text("pond"))
            session.answer("/data/visit[1]/who", Answer.One("h1"))
            session.answer("/data/visit[1]/next", Answer.One("h1"))
            val visits = session.find("/data/visit") as RepeatNode
            val taken = session.removeEntry(visits.entries.single().id).removal
            session.answer("villages", Answer.Text("road"))
            session.putBack(taken)
            assertEquals("h1", session.question("/data/visit[1]/who").written)
            assertEquals(listOf("Two", "One (gone)"), session.choices("/data/visit[1]/who"))
            assertNull(session.question("/data/visit[1]/next").written)
        }
    }

    @Test
    fun aRuleGetsItsWordsFromTheBeginningOn() = runBlocking<Unit> {
        val form = SmallForm.xml(
            "<who/><called/><old/>",
            select("who", "[status = 'open']") + input("old"),
            bind("called", "type=\"string\" calculate=\"jr:choice-name(/data/who, '/data/who')\"") +
                bind("old", "type=\"string\" relevant=\"/data/called = 'One'\""),
            list
        )
        val draft = load(form, "h1,One,,open").open().use { session ->
            session.answer("who", Answer.One("h1"))
            session.answer("old", Answer.Text("still here"))
            session.save()
        }
        load(form, "h1,One,,visited").open(again(draft)).use { session ->
            assertEquals("still here", session.question("old").written)
            assertTrue("<called>One</called>" in session.finished().xml)
        }
    }

    /** Every village counts its houses from 1, so the number alone does not say which house it was. */
    @Test
    fun aValueThatSeveralRowsHaveGetsTheWordsOfItsOwnRowOrNone() = runBlocking<Unit> {
        val filter = "[village = /data/village][status = 'open']"
        val form = SmallForm.xml(
            "<village/><who/><name/>",
            input("village") + select("who", filter),
            bind("name", "calculate=\"jr:choice-name(/data/who, '/data/who')\""),
            list
        )
        val before = "1,Pond One,pond,open\n2,Pond Two,pond,open\n1,Road One,road,open\n2,Road Two,road,open"
        val draft = load(form, before).open().use { session ->
            session.answer("village", Answer.Text("road"))
            session.answer("who", Answer.One("1"))
            session.save()
        }
        val rows = mapOf(
            before.replace("Road One,road,open", "Road One,road,visited") to "Road One",
            before.replace("1,Road One,road,open\n", "") to "1",
            // With one house left for each number, it is still the house that it was.
            "1,Pond One,pond,open\n2,Road Two,road,open\n1,Road One,road,visited" to "Road One"
        )
        for ((later, name) in rows) {
            load(form, later).open(again(draft)).use { session ->
                assertEquals(listOf("Road Two", "$name (gone)"), session.choices("who"))
                assertTrue(name, "<name>$name</name>" in session.finished().xml)
            }
        }
        // Here each number stands for one house, which has come to another village. Empty rows say nothing.
        load(form, "1,Road One,hill,open\n2,Road Two,road,open\n,,,\n,,,").open(again(draft)).use { session ->
            assertEquals(listOf("Road Two", "Road One (gone)"), session.choices("who"))
        }
    }

    @Test
    fun aFileWithSeveralListsGivesTheWordsOfTheRightOne() = runBlocking<Unit> {
        val body = "<input ref=\"/data/who\" query=\"instance('village')/root/item[status = 'open']\">" +
            "<label>who</label></input>"
        val form = SmallForm.xml("<who/>", body)
        val rows = "list_name,name,label,status\ndistrict,1,North,open\nvillage,1,Pond,"

        suspend fun load(status: String) = SmallForm.load(form, FormFiles { "$rows$status".byteInputStream() })
        val draft = load("open").open().use { session ->
            session.answer("who", Answer.One("1"))
            session.save()
        }
        load("closed").open(again(draft)).use { assertEquals(listOf("Pond (gone)"), it.choices("who")) }
    }

    @Test
    fun anAnswerThatNoListEverHadIsNotTakenFromTheApp() = runBlocking<Unit> {
        val form = load(SmallForm.xml("<who/>", select("who"), model = list), "h1,One,,")
        form.open(SessionOptions(prefill = mapOf("who" to "h9"))).use { session ->
            assertNull(session.question("who").written)
            assertEquals(listOf("One"), session.choices("who"))
        }
    }

    @Test
    fun manySuchAnswersFromALongListTakeNoLongTime() = runBlocking<Unit> {
        val form =
            SmallForm.xml(
                "<visit><by/></visit>",
                repeat("visit", select("visit/by", "[status = 'open']")),
                model = list
            )
        val rows = (1..20_000).joinToString("\n") { "h$it,House $it,,visited" }
        val visits = (1..500).joinToString("") { "<visit><by>h$it</by></visit>" }
        val record = SavedRecord("<data id=\"test\">$visits<meta><instanceID>uuid:1</instanceID></meta></data>")
        val definition = load(form, rows)
        val started = System.nanoTime()
        definition.open(SessionOptions(SessionMode.EDIT, record = record)).use { session ->
            assertEquals(listOf("House 500 (gone)"), session.choices("/data/visit[500]/by"))
            session.finished()
        }
        val seconds = (System.nanoTime() - started) / 1e9
        assertTrue("It took $seconds s", seconds < 10)
        Evidence.write(
            "gone-choices",
            listOf(
                "To change a record with 500 answers that have left a list of 20,000: %.0f ms".format(seconds * 1000)
            )
        )
    }
}
