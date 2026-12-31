// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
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

/** A ranking is about all choices of its list. The shared cases have the lists that an answer narrows down. */
class RankingTest {
    private fun rank(name: String, nodes: String, value: String = "name"): String =
        "<odk:rank ref=\"/data/$name\"><label>$name</label><itemset nodeset=\"$nodes\">" +
            "<value ref=\"$value\"/><label ref=\"$value\"/></itemset></odk:rank>"

    private val ranked = "type=\"odk:rank\""

    private suspend fun FormSession.rank(path: String, order: String) = answer(path, Answer.Several(order.split(' ')))

    private suspend fun FormSession.order(path: String = "order"): String? = question(path).written

    private suspend fun FormSession.name(entry: Int, name: String) = answer("/data/p[$entry]/name", Answer.Text(name))

    private suspend fun FormSession.people() = find("/data/p") as RepeatNode

    /** People of the household, put in order by who eats first. */
    private suspend fun household(nodes: String, count: String = "", binds: String = "") = SmallForm.load(
        SmallForm.xml(
            "<n/><p><name/><age/></p><order/>",
            input("n") + repeat("p", input("p/name") + input("p/age"), count) + rank("order", nodes),
            bind("n", "type=\"int\"") + bind("p/age", "type=\"int\"") + bind("order", ranked) + binds
        )
    )

    private suspend fun FormSession.fill(vararg names: String) {
        for ((i, name) in names.withIndex()) {
            if (people().entries.size <= i) addEntry(people().id)
            name(i + 1, name)
        }
    }

    @Test
    fun ofTheEntriesOfARepeatIsAskedAgainWhenOneJoinsLeavesOrIsRenamed() = runBlocking<Unit> {
        household("/data/p[./name != '']").open().use { session ->
            session.fill("Asha", "Babul")
            session.rank("order", "Babul Asha")
            session.addEntry(session.people().id)
            assertEquals("an entry without a name is no choice yet", "Babul Asha", session.order())
            session.name(3, "Chitra")
            assertNull(session.order())
            session.rank("order", "Babul Chitra Asha")
            session.name(1, "Usha")
            assertNull(session.order())
            session.rank("order", "Babul Chitra Usha")
            session.removeEntry(session.people().entries[2].id)
            assertNull(session.order())
        }
    }

    /** The filter says nothing about the name, though it is what makes the choice. */
    @Test
    fun andWhenOnlyTheValueOfAChoiceChanges() = runBlocking<Unit> {
        household("/data/p[./age &gt; 15]").open().use { session ->
            session.fill("Asha", "Babul")
            for (i in 1..2) session.answer("/data/p[$i]/age", Answer.Number(30.0))
            session.rank("order", "Babul Asha")
            session.name(2, "Bimal")
            assertNull(session.order())
            assertEquals(listOf("Asha", "Bimal"), session.question("order").choices.map { it.value })
        }
    }

    @Test
    fun andWhenEntriesComeWithNamesOfTheirOwn() = runBlocking<Unit> {
        val named = bind("p/name", "type=\"string\" calculate=\"concat('P', position(..))\"")
        household("/data/p[./name != '']", binds = named).open().use { session ->
            session.rank("order", "P1")
            session.addEntry(session.people().id)
            assertNull(session.order())
            assertEquals(listOf("P1", "P2"), session.question("order").choices.map { it.value })
        }
        household("/data/p[./name != '']", "jr:count=\"/data/n\"", named).open().use { session ->
            session.answer("n", Answer.Number(2.0))
            session.rank("order", "P2 P1")
            session.answer("n", Answer.Number(3.0))
            assertNull(session.order())
            session.rank("order", "P2 P3 P1")
            session.answer("n", Answer.Number(1.0))
            assertNull(session.order())
        }
    }

    @Test
    fun andWhenEverybodyInItIsHidden() = runBlocking<Unit> {
        val form = SmallForm.load(
            SmallForm.xml(
                "<consent/><home><p><name/></p></home><order/>",
                input("consent") + "<group ref=\"/data/home\"><label>home</label>" +
                    repeat("home/p", input("home/p/name")) + "</group>" + rank("order", "/data/home/p[./name != '']"),
                bind("home", "relevant=\"/data/consent = 'yes'\"") + bind("order", ranked)
            )
        )
        form.open().use { session ->
            session.answer("consent", Answer.Text("yes"))
            session.answer("/data/home/p[1]/name", Answer.Text("Asha"))
            session.rank("order", "Asha")
            session.answer("consent", Answer.Text("no"))
            assertNull(session.order())
        }
    }

    /** Everybody says who helps them most, so a name stands in the answers of all the others. */
    @Test
    fun ofTheEntriesInEachOfThemIsAskedAgainInAllOfThem() = runBlocking<Unit> {
        val form = SmallForm.load(
            SmallForm.xml(
                "<p><name/><helpers/></p>",
                repeat("p", input("p/name") + rank("p/helpers", "/data/p[./name != '']")),
                bind("p/helpers", ranked)
            )
        )
        form.open().use { session ->
            suspend fun orders() = (1..2).map { session.order("/data/p[$it]/helpers") }
            session.fill("Asha", "Babul")
            for (i in 1..2) session.rank("/data/p[$i]/helpers", "Babul Asha")
            assertEquals("answering one leaves the others alone", listOf("Babul Asha", "Babul Asha"), orders())
            session.name(2, "Bimal")
            assertEquals(listOf(null, null), orders())
        }
    }

    @Test
    fun undoGivesItBackWithTheEntryUnlessItWasAnsweredAnew() = runBlocking<Unit> {
        val form = household("/data/p[./name != '']")
        form.open().use { session ->
            session.fill("Asha", "Babul", "Chitra")
            session.rank("order", "Babul Chitra Asha")
            val removal = session.removeEntry(session.people().entries[0].id).removal
            assertNull(session.order())
            session.putBack(removal)
            assertEquals("Babul Chitra Asha", session.order())

            val again = session.removeEntry(session.people().entries[0].id).removal
            session.rank("order", "Chitra Babul")
            session.putBack(again)
            assertNull("not all are in the new order", session.order())
        }
    }

    /** A choice that joined it was never ranked. One that left it stays: such a filter rules nothing out for certain. */
    @Test
    fun aHiddenOneIsLookedAtWhenItApplies() = runBlocking<Unit> {
        val form = SmallForm.load(
            SmallForm.xml(
                "<ask/><n/><order/>",
                input("ask") + input("n") + rank("order", "instance('l')/root/item[size &lt;= /data/n]"),
                bind("n", "type=\"int\"") + bind("order", "$ranked relevant=\"/data/ask = 'yes'\""),
                "<instance id=\"l\"><root><item><name>a</name><size>1</size></item><item><name>b</name>" +
                    "<size>2</size></item><item><name>c</name><size>3</size></item></root></instance>"
            )
        )
        for ((later, expected) in listOf(2.0 to "b a", 3.0 to null, 1.0 to "b a")) {
            var draft = form.open().use { session ->
                session.answer("ask", Answer.Text("yes"))
                session.answer("n", Answer.Number(2.0))
                session.rank("order", "b a")
                session.answer("ask", Answer.Text("no"))
                session.save()
            }
            draft = form.open(SessionOptions(draft = draft)).use { session ->
                session.answer("n", Answer.Number(later))
                session.save()
            }
            form.open(SessionOptions(draft = draft)).use { session ->
                session.answer("ask", Answer.Text("yes"))
                assertEquals("$later", expected, session.order())
            }
        }
    }

    /** A crop that is no longer in the list was ranked with the others. One that is new was not. */
    @Test
    fun ofAListThatWasRenewedStaysOnlyWithoutNewChoices() = runBlocking<Unit> {
        val form = SmallForm.xml(
            "<order/>",
            rank("order", "instance('l')/root/item"),
            bind("order", ranked),
            "<instance id=\"l\" src=\"jr://file-csv/l.csv\"/>"
        )

        suspend fun load(rows: String) = SmallForm.load(form, FormFiles { "name,label\n$rows".byteInputStream() })
        val record = load("rice,Rice\njute,Jute\ntea,Tea").open().use { session ->
            session.rank("order", "tea rice jute")
            session.finished().xml
        }

        suspend fun see(rows: String, mode: SessionMode) =
            load(rows).open(SessionOptions(mode, record = SavedRecord(record))).use { session ->
                val question = session.question("order")
                question.written to question.choices.joinToString(" ") { it.value + if (it.isGone) "?" else "" }
            }
        val less = "rice,Rice\ntea,Tea"
        val more = "rice,Rice\njute,Jute\ntea,Tea\nonion,Onion"
        assertEquals("tea rice jute" to "rice tea jute?", see(less, SessionMode.EDIT))
        assertEquals(null to "rice jute tea onion", see(more, SessionMode.EDIT))
        assertEquals("tea rice jute" to "rice tea jute?", see(less, SessionMode.VIEW))
        assertEquals("tea rice jute" to "rice jute tea", see(more, SessionMode.VIEW))
    }

    @Test
    fun aRankingInADraftStaysWithTheEntriesThatItNames() = runBlocking<Unit> {
        val form = household("/data/p[./name != '']")
        val draft = form.open().use { session ->
            session.fill("Asha", "Babul")
            session.rank("order", "Babul Asha")
            session.save()
        }
        form.open(SessionOptions(draft = draft)).use { session ->
            assertEquals("Babul Asha", session.order())
            val xml = session.finished().xml
            assertTrue(xml, "<order>Babul Asha</order>" in xml)
        }
    }

    /**
     * Only an order that holds a choice can hold on to it. Once it is asked again, it is about what is in the list now,
     * and nobody has to rank what was not chosen.
     */
    @Test
    fun askedAgainItIsNotAboutWhatHasLeftTheList() = runBlocking<Unit> {
        val items = listOf("soil", "water", "sale", "seed").joinToString("") { "<item><name>$it</name></item>" }
        val form = SmallForm.load(
            SmallForm.xml(
                "<topics/><order/>",
                input("topics") + rank("order", "instance('l')/root/item[selected(/data/topics, name)]"),
                bind("order", "$ranked relevant=\"contains(/data/topics, ' ')\""),
                "<instance id=\"l\"><root>$items</root></instance>"
            )
        )

        suspend fun FormSession.topics(topics: String): Pair<String?, String> {
            answer("topics", Answer.Text(topics))
            val question = question("order")
            return question.written to question.choices.joinToString(" ") { it.value + if (it.isGone) "?" else "" }
        }

        /** Hidden with this order in it, and opened again. */
        suspend fun draft(order: String) = form.open().use { session ->
            session.topics(order)
            session.rank("order", order)
            session.topics("soil")
            session.save()
        }
        form.open(SessionOptions(draft = draft("water soil"))).use { session ->
            assertEquals(null to "water sale", session.topics("water sale"))
            session.rank("order", "sale water")
            assertTrue("<order>sale water</order>" in session.finished().xml)
        }
        form.open(SessionOptions(draft = draft("water soil sale"))).use { session ->
            val kept = "water soil sale" to "water sale soil?"
            assertEquals(kept, session.topics("water sale"))
            assertEquals(null to "water sale seed", session.topics("water sale seed"))
            assertEquals("as before", kept, session.topics("water sale"))
        }
    }
}
