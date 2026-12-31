// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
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

/** How long it takes to hold the answers of many entries against their lists. */
class ListSpeedTest {
    /**
     * A thousand people who each name one of the others. Letter by letter, every answer that names the person whose
     * name is written has to be looked at, and with the third filter each of them has a list of its own.
     */
    @Test
    fun aThousandPeopleWhoNameEachOtherStayQuick() = runBlocking<Unit> {
        val filters = mapOf(
            "without a filter" to "/data/p[./name != '']",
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
        val friend = "<select1 ref=\"/data/p/friend\"><label>friend</label>" +
            "<itemset nodeset=\"$nodes\"><value ref=\"name\"/><label ref=\"name\"/></itemset></select1>"
        val form = SmallForm.load(
            SmallForm.xml(
                "<p><name/><age/><friend/></p><n/>",
                repeat("p", input("p/name") + input("p/age") + friend) + input("n"),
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
                    session.answer("/data/p[2]/name", Answer.Text(name))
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
