// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.FinaliseResult
import io.github.obhijatra.app.engine.api.FormSession
import io.github.obhijatra.app.engine.api.ProblemKind
import io.github.obhijatra.app.engine.api.RepeatNode
import io.github.obhijatra.app.engine.api.SavedRecord
import io.github.obhijatra.app.engine.api.SessionMode
import io.github.obhijatra.app.engine.api.SessionOptions
import io.github.obhijatra.app.engine.javarosa.SmallForm.bind
import io.github.obhijatra.app.engine.javarosa.SmallForm.input
import io.github.obhijatra.app.engine.javarosa.SmallForm.repeat
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** Answers that name an entry of a repeat, or a row of a list that follows other answers, when that changes. */
class ListAnswersTest {
    private val named = "/data/p[./name != '']"

    private fun choose(
        name: String,
        nodes: String,
        kind: String = "select1",
        label: String = "name",
        more: String = ""
    ) = "<$kind ref=\"/data/$name\"><label>$name</label>" +
        "<itemset nodeset=\"$nodes\"><value ref=\"name\"/><label ref=\"$label\"/></itemset>$more</$kind>"

    private suspend fun FormSession.text(path: String, text: String) = answer(path, Answer.Text(text))

    private suspend fun FormSession.one(path: String, value: String) = answer(path, Answer.One(value))

    private suspend fun FormSession.several(path: String, values: String) =
        answer(path, Answer.Several(values.split(' ')))

    private suspend fun FormSession.seen(vararg paths: String): List<String?> = paths.map { question(it).written }

    private suspend fun FormSession.entries(path: String = "/data/p") = (find(path) as RepeatNode).entries

    /** Writes the names, each into an entry of its own. */
    private suspend fun FormSession.meet(vararg names: String) {
        names.forEachIndexed { i, name ->
            if (entries().size <= i) addEntry((find("/data/p") as RepeatNode).id)
            text("/data/p[${i + 1}]/name", name)
        }
    }

    /** People who each name a friend and those who help them; one of them is the head. */
    private suspend fun household(nodes: String = named, binds: String = "") = SmallForm.load(
        SmallForm.xml(
            "<p><name/><age/><friend/><helpers/></p><head/><team/>",
            repeat(
                "p",
                input("p/name") + input("p/age") + choose("p/friend", nodes) + choose("p/helpers", nodes, "select")
            ) + choose("head", nodes) + choose("team", nodes, "select"),
            binds
        )
    )

    private val all = arrayOf(
        "/data/p[1]/friend",
        "/data/p[1]/helpers",
        "/data/p[2]/friend",
        "/data/p[2]/helpers",
        "head",
        "team"
    )
    private val everybodyNamesBabul = listOf("Babul", "Asha Babul", "Babul", "Asha Babul", "Babul", "Asha Babul")
    private val withoutHim = listOf(null, "Asha", null, "Asha", null, "Asha")

    private suspend fun FormSession.nameBabul() {
        meet("Asha", "Babul")
        for (path in all) if (path.last() in "sm") several(path, "Asha Babul") else one(path, "Babul")
        assertEquals(everybodyNamesBabul, seen(*all))
    }

    @Test
    fun whoHasAnotherNameIsNoAnswerAnyMoreInAnyEntry() = runBlocking<Unit> {
        val form = household(binds = bind("p/friend", "required=\"true()\""))
        form.open().use { session ->
            session.nameBabul()
            session.text("/data/p[2]/name", "Bimal")
            assertEquals(withoutHim, session.seen(*all))
            val problems = (session.finalise() as FinaliseResult.Problems).problems
            val asked = problems.map { it.path to it.kind }
            val friends = listOf("/data/p[1]/friend", "/data/p[2]/friend")
            assertEquals("they are asked again", friends.map { it to ProblemKind.REQUIRED }, asked)

            session.text("/data/p[2]/name", "Babul")
            assertEquals("and it counts again with the old name", everybodyNamesBabul, session.seen(*all))
            assertTrue(session.finalise() is FinaliseResult.Ready)
        }
    }

    @Test
    fun aNameThatIsCorrectedLetterByLetterTakesNothingAway() = runBlocking<Unit> {
        household().open().use { session ->
            session.nameBabul()
            for (name in listOf("Babu", "Bab", "", "B", "Bab", "Babu", "Babul")) session.text("/data/p[2]/name", name)
            assertEquals(everybodyNamesBabul, session.seen(*all))
        }
    }

    @Test
    fun whatWasAnsweredAnewMeanwhileStays() = runBlocking<Unit> {
        household().open().use { session ->
            session.nameBabul()
            session.text("/data/p[2]/name", "Bimal")
            session.one("/data/p[1]/friend", "Asha")
            session.several("team", "Asha Bimal")
            session.text("/data/p[2]/name", "Babul")
            val expected = listOf("Asha", "Asha Babul", "Babul", "Asha Babul", "Babul", "Asha")
            assertEquals(expected, session.seen(*all))
        }
    }

    @Test
    fun soIsWhoeverTheFilterLeavesOutNow() = runBlocking<Unit> {
        household("/data/p[./name != '' and ./age &gt; 17]", bind("p/age", "type=\"int\"")).open().use { session ->
            session.meet("Asha", "Babul")
            for (i in 1..2) session.answer("/data/p[$i]/age", Answer.Number(30.0))
            session.nameBabul()
            session.answer("/data/p[2]/age", Answer.Number(3.0))
            assertEquals(withoutHim, session.seen(*all))
            session.answer("/data/p[2]/age", Answer.Number(31.0))
            assertEquals(everybodyNamesBabul, session.seen(*all))
        }
    }

    @Test
    fun andWhoeverDoesNotTakePart() = runBlocking<Unit> {
        val form = SmallForm.load(
            SmallForm.xml(
                "<p><joins/><who><name/></who><friend/></p>",
                repeat(
                    "p",
                    input("p/joins") + input("p/who/name") +
                        "<select1 ref=\"/data/p/friend\"><label>friend</label><itemset " +
                        "nodeset=\"/data/p[./who/name != '']\"><value ref=\"who/name\"/><label ref=\"who/name\"/>" +
                        "</itemset></select1>"
                ),
                bind("p/who", "relevant=\"../joins != 'no'\"")
            )
        )
        form.open().use { session ->
            session.addEntry((session.find("/data/p") as RepeatNode).id)
            session.text("/data/p[1]/who/name", "Asha")
            session.text("/data/p[2]/who/name", "Babul")
            session.one("/data/p[1]/friend", "Babul")
            session.text("/data/p[2]/joins", "no")
            assertEquals(listOf(null), session.seen("/data/p[1]/friend"))
            session.text("/data/p[2]/joins", "yes")
            assertEquals(listOf("Babul"), session.seen("/data/p[1]/friend"))
        }
    }

    /** Each of them is on a list of its own: all others. */
    @Test
    fun theSameHoldsForAListThatIsAnotherInEveryEntry() = runBlocking<Unit> {
        household("/data/p[./name != '' and ./name != current()/../name]").open().use { session ->
            session.meet("Asha", "Babul", "Chitra")
            session.one("/data/p[1]/friend", "Babul")
            session.several("/data/p[3]/helpers", "Asha Babul")
            session.text("/data/p[2]/name", "Bimal")
            assertEquals(listOf(null, "Asha"), session.seen("/data/p[1]/friend", "/data/p[3]/helpers"))
            session.text("/data/p[2]/name", "Babul")
            assertEquals(listOf("Babul", "Asha Babul"), session.seen("/data/p[1]/friend", "/data/p[3]/helpers"))
            session.text("/data/p[1]/name", "Babul")
            assertEquals("nobody is a friend of their own", listOf(null), session.seen("/data/p[1]/friend"))
        }
    }

    @Test
    fun whoLeavesAndComesBackIsNamedAsBefore() = runBlocking<Unit> {
        household().open().use { session ->
            session.nameBabul()
            val here = arrayOf("/data/p[1]/friend", "/data/p[1]/helpers", "head", "team")
            val removal = session.removeEntry(session.entries()[1].id).removal
            assertEquals(listOf(null, "Asha", null, "Asha"), session.seen(*here))
            session.one("head", "Asha")
            session.putBack(removal)
            val expected = listOf("Babul", "Asha Babul", "Babul", "Asha Babul", "Asha", "Asha Babul")
            assertEquals("only the head was answered anew", expected, session.seen(*all))
        }
    }

    @Test
    fun soIsWhoIsTypedInAgain() = runBlocking<Unit> {
        household().open().use { session ->
            session.nameBabul()
            session.removeEntry(session.entries()[1].id)
            session.meet("Asha", "Babul")
            assertEquals(listOf("Babul", "Asha Babul", null, null, "Babul", "Asha Babul"), session.seen(*all))
        }
    }

    @Test
    fun andWhoIsLeftOutForAMomentByTheNumberOfPeople() = runBlocking<Unit> {
        val form = SmallForm.load(
            SmallForm.xml(
                "<n/><p><name/></p><head/>",
                input("n") + repeat("p", input("p/name"), "jr:count=\"/data/n\"") + choose("head", named),
                bind("n", "type=\"int\"")
            )
        )
        form.open().use { session ->
            session.answer("n", Answer.Number(2.0))
            session.meet("Asha", "Babul")
            session.one("head", "Babul")
            session.answer("n", Answer.Number(1.0))
            assertEquals(listOf(null), session.seen("head"))
            session.answer("n", Answer.Number(2.0))
            assertEquals(listOf("Babul"), session.seen("head"))
        }
    }

    /** When it goes nobody has answered, and nobody has when it comes back; what the form reads then is how it is. */
    @Test
    fun aListSetsNothingOffAndIsRightWhenAnAnswerDoes() = runBlocking<Unit> {
        fun set(field: String, value: String) =
            "<setvalue ref=\"/data/$field\" event=\"xforms-value-changed\" value=\"$value\"/>"
        val form = SmallForm.load(
            SmallForm.xml(
                "<p><name/></p><head/><why/><seen/>",
                repeat(
                    "p",
                    input("p/name").replace("</input>", set("seen", "concat('head: ', /data/head)") + "</input>")
                ) +
                    choose("head", named, more = set("why", "''")) + input("why") + input("seen")
            )
        )
        form.open().use { session ->
            session.meet("Asha")
            session.one("head", "Asha")
            session.text("why", "She has the land")
            session.text("/data/p[1]/name", "Asma")
            assertEquals(listOf(null, "She has the land", "head: "), session.seen("head", "why", "seen"))
            session.text("/data/p[1]/name", "Asha")
            assertEquals(listOf("Asha", "She has the land", "head: Asha"), session.seen("head", "why", "seen"))
        }
    }

    @Test
    fun whatTheFormWritesItselfCountsAsAnAnswer() = runBlocking<Unit> {
        val clear = "<setvalue ref=\"/data/head\" event=\"xforms-value-changed\" value=\"''\"/>"
        val form = SmallForm.load(
            SmallForm.xml(
                "<p><name/></p><head/><n/><deputy/><again/>",
                repeat("p", input("p/name")) + choose("head", named) + input("n") + choose("deputy", named) +
                    input("again").replace("</input>", "$clear</input>"),
                bind("deputy", "type=\"string\" calculate=\"/data/n\"")
            )
        )
        form.open().use { session ->
            session.meet("Asha")
            session.one("head", "Asha")
            session.text("n", "Asha")
            session.text("/data/p[1]/name", "Asma")
            session.text("/data/p[1]/name", "Asha")
            assertEquals(listOf("Asha", "Asha"), session.seen("head", "deputy"))
            session.text("/data/p[1]/name", "Asma")
            session.text("again", "yes")
            session.answer("n", null)
            session.text("/data/p[1]/name", "Asha")
            assertEquals(listOf(null, null), session.seen("head", "deputy"))
        }
    }

    /** What is worked out in one entry says nothing about the answers in the others. */
    @Test
    fun andDoesSoInItsOwnEntry() = runBlocking<Unit> {
        val form = SmallForm.load(
            SmallForm.xml(
                "<p><name/><n/><deputy/></p>",
                repeat("p", input("p/name") + input("p/n") + choose("p/deputy", named)),
                bind("p/deputy", "type=\"string\" calculate=\"../n\"")
            )
        )
        form.open().use { session ->
            session.meet("Asha", "Babul")
            for (i in 1..2) session.text("/data/p[$i]/n", "Asha")
            session.text("/data/p[1]/name", "Asma")
            session.answer("/data/p[2]/n", null)
            session.text("/data/p[1]/name", "Asha")
            assertEquals(listOf("Asha", null), session.seen("/data/p[1]/deputy", "/data/p[2]/deputy"))
        }
    }

    @Test
    fun aChoiceThatIsWrittenInTheFormIsNoOtherWay() = runBlocking<Unit> {
        val copy = "<setvalue ref=\"/data/b\" event=\"xforms-value-changed\" value=\"/data/a\"/>"
        val item = "<item><label>X</label><value>x</value></item>"
        val form = SmallForm.load(
            SmallForm.xml(
                "<a/><b/>",
                input("a").replace("</input>", "$copy</input>") +
                    "<select1 ref=\"/data/b\"><label>b</label>$item</select1>"
            )
        )
        form.open().use { session ->
            session.text("a", "x")
            assertEquals(listOf("x"), session.seen("b"))
            session.text("a", "something else")
            assertEquals(listOf(null), session.seen("b"))
        }
    }

    /** `/data/p` as a form written by hand can have it, without a filter. */
    @Test
    fun aListOfAllEntriesHasThemAllInEachOfThem() = runBlocking<Unit> {
        household("/data/p").open().use { session ->
            session.nameBabul()
            assertEquals(listOf("Asha", "Babul"), session.question("/data/p[1]/friend").choices.map { it.value })
            session.text("/data/p[2]/name", "Bimal")
            assertEquals(withoutHim, session.seen(*all))
        }
    }

    private val lists = "<instance id=\"l\"><root><item><name>two</name><least>2</least></item>" +
        "<item><name>three</name><least>3</least></item></root></instance>"

    /** A list of the form that follows what is said in other entries: by a total, or by looking there. */
    @Test
    fun aListOfTheFormIsLookedAtInEveryEntryThatItChangesFor() = runBlocking<Unit> {
        val byTotal = "instance('l')/root/item[least &lt;= /data/n]"
        val byOther = "instance('l')/root/item[name = current()/../../p[1]/name or least = 3]"
        val form = SmallForm.load(
            SmallForm.xml(
                "<p><name/><size/><same/></p><n/>",
                repeat("p", input("p/name") + choose("p/size", byTotal) + choose("p/same", byOther)),
                bind("n", "type=\"int\" calculate=\"count(/data/p[./name != ''])\""),
                lists
            )
        )
        form.open().use { session ->
            session.meet("two", "b", "c")
            for (i in 1..3) session.one("/data/p[$i]/size", "three")
            for (i in 1..3) session.one("/data/p[$i]/same", "two")
            val sizes = Array(3) { "/data/p[${it + 1}]/size" }
            val same = Array(3) { "/data/p[${it + 1}]/same" }
            session.answer("/data/p[3]/name", null)
            assertEquals(listOf(null, null, null), session.seen(*sizes))
            session.text("/data/p[3]/name", "c")
            assertEquals(listOf("three", "three", "three"), session.seen(*sizes))
            session.text("/data/p[1]/name", "a")
            assertEquals(listOf(null, null, null), session.seen(*same))
            session.text("/data/p[1]/name", "two")
            assertEquals(listOf("two", "two", "two"), session.seen(*same))
        }
    }

    /** A village, a house in it, and a person in that. */
    @Test
    fun listsThatFollowEachOtherComeBackTogether() = runBlocking<Unit> {
        val rows = listOf("h1" to "pond", "h2" to "road", "Asha" to "h1", "Babul" to "h2")
            .joinToString("") { (name, of) -> "<item><name>$name</name><of>$of</of></item>" }
        val form = SmallForm.load(
            SmallForm.xml(
                "<v><asked/></v><village/><house/><person/>",
                input("v/asked") + input("village") + choose("house", "instance('l')/root/item[of = /data/village]") +
                    choose("person", "instance('l')/root/item[of = /data/house]"),
                bind("village", "relevant=\"/data/v/asked != 'no'\""),
                "<instance id=\"l\"><root>$rows</root></instance>"
            )
        )
        form.open().use { session ->
            session.text("village", "pond")
            session.one("house", "h1")
            session.one("person", "Asha")
            session.text("village", "road")
            assertEquals(listOf(null, null), session.seen("house", "person"))
            session.text("village", "pond")
            assertEquals(listOf("h1", "Asha"), session.seen("house", "person"))
            session.text("v/asked", "no")
            assertEquals(listOf(null, null), session.seen("house", "person"))
            session.text("v/asked", "yes")
            assertEquals(listOf("h1", "Asha"), session.seen("house", "person"))
        }
    }

    /** Whoever left the list before the record was opened stays, marked, whatever happens to the others. */
    @Test
    fun whoHadLeftBeforeIsStillKeptAndMarked() = runBlocking<Unit> {
        val form = household()
        val here = arrayOf("/data/p[1]/friend", "/data/p[1]/helpers", "head", "team")
        val xml = form.open().use { session ->
            session.nameBabul()
            session.finished().xml
        }
        // Somebody has taken him out of the finished record by hand.
        val without = xml.replace(Regex("<p><name>Babul.*?</p>"), "<p><name>Chitra</name></p>")
        form.open(SessionOptions(mode = SessionMode.EDIT, record = SavedRecord(without))).use { session ->
            val kept = listOf("Babul", "Asha Babul", "Babul", "Asha Babul")
            assertEquals(kept, session.seen(*here))
            session.text("/data/p[1]/name", "Asma")
            assertEquals(listOf("Babul", "Babul", "Babul", "Babul"), session.seen(*here))
            session.text("/data/p[1]/name", "Asha")
            assertEquals(kept, session.seen(*here))
            val offered = session.question("/data/p[1]/friend").choices.map { it.value to it.isGone }
            assertEquals(listOf("Asha" to false, "Chitra" to false, "Babul" to true), offered)
        }
    }

    /** The app must not go round in a circle, and what is on the screen must be what is in the record. */
    @Test
    fun aListThatLosesWhatIsChosenFromItComesToRest() = runBlocking<Unit> {
        val form = SmallForm.load(
            SmallForm.xml(
                "<p><name/><friend/></p><chosen/>",
                repeat("p", input("p/name") + choose("p/friend", "/data/p[not(selected(/data/chosen, ./name))]")),
                bind("chosen", "type=\"string\" calculate=\"join(' ', /data/p/friend)\"")
            )
        )
        form.open().use { session ->
            session.meet("Asha", "Babul")
            session.one("/data/p[1]/friend", "Babul")
            val friend = session.question("/data/p[1]/friend")
            assertEquals(null, friend.written)
            assertEquals(listOf("Asha", "Babul"), friend.choices.map { it.value })
        }
    }

    /**
     * A thousand people who each name one of the others. Letter by letter, every answer that names the person whose
     * name is written has to be looked at, and with the third filter each of them has a list of its own.
     */
    @Test
    fun aThousandPeopleWhoNameEachOtherStayQuick() = runBlocking<Unit> {
        val filters = mapOf(
            "without a filter" to named,
            "with a filter" to "/data/p[./name != '' and ./age &gt; 17]",
            "of all others" to "/data/p[./name != '' and ./name != current()/../name]"
        )
        val lines = filters.map { (name, nodes) ->
            val (one, all) = timesOf(nodes)
            val figures = "%.0f ms for a letter in a name that one person gave, %.0f ms when all gave it"
            "- 1,000 people who name each other, list $name: " + figures.format(one, all)
        }
        Evidence.write("speed-people", lines)
    }

    private suspend fun timesOf(nodes: String): Pair<Double, Double> {
        val form = SmallForm.load(
            SmallForm.xml(
                "<p><name/><age/><friend/></p><n/>",
                repeat("p", input("p/name") + input("p/age") + choose("p/friend", nodes)) + input("n"),
                bind("p/age", "type=\"int\"") +
                    bind("n", "type=\"int\" calculate=\"count(/data/p[./friend != ''])\"")
            )
        )

        fun record(friendOf: (Int) -> String) =
            (1..MANY).joinToString("", "<data id=\"test\" version=\"1\">", "</data>") {
                "<p><name>P$it</name><age>30</age><friend>${friendOf(it)}</friend></p>"
            }

        suspend fun middleOf(xml: String, left: Int): Double =
            form.open(SessionOptions(mode = SessionMode.EDIT, record = SavedRecord(xml))).use { session ->
                val times = listOf("P2x", "P2xy", "P2x", "P2", "P2x", "P2").map { name ->
                    val started = System.nanoTime()
                    session.text("/data/p[2]/name", name)
                    val expected = if (name == "P2") MANY else left
                    assertEquals("$expected", session.question("n").written)
                    (System.nanoTime() - started) / 1e6
                }
                times.sorted()[times.size / 2].also { assertTrue("$times", it < MOST_MILLIS) }
            }
        val nextOne = record { "P${it % MANY + 1}" }
        val theSecond = record { if (it == 2) "P1" else "P2" }
        return middleOf(nextOne, left = MANY - 1) to middleOf(theSecond, left = 1)
    }

    private companion object {
        const val MANY = 1000

        /** Of a computer, and wide: it is there to notice work that grows with the square of the number of people. */
        const val MOST_MILLIS = 1500.0
    }
}
