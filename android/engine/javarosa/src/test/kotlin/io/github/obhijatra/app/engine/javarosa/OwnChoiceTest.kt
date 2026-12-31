// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.FormSession
import io.github.obhijatra.app.engine.api.RepeatNode
import io.github.obhijatra.app.engine.javarosa.SmallForm.bind
import io.github.obhijatra.app.engine.javarosa.SmallForm.input
import io.github.obhijatra.app.engine.javarosa.SmallForm.repeat
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** Lists that change with the very answer that is chosen from them. */
class OwnChoiceTest {
    private fun choose(name: String, nodes: String, kind: String = "select1") =
        "<$kind ref=\"/data/$name\"><label>$name</label>" +
            "<itemset nodeset=\"$nodes\"><value ref=\"name\"/><label ref=\"name\"/></itemset></$kind>"

    private suspend fun FormSession.text(path: String, text: String) = answer(path, Answer.Text(text))

    private suspend fun FormSession.one(path: String, value: String) = answer(path, Answer.One(value))

    private suspend fun FormSession.several(path: String, values: String) =
        answer(path, Answer.Several(values.split(' ')))

    private suspend fun FormSession.seen(vararg paths: String): List<String?> = paths.map { question(it).written }

    /** Writes the names, each into an entry of its own. */
    private suspend fun FormSession.meet(vararg names: String) = names.forEachIndexed { i, name ->
        if (i > 0) addEntry((find("/data/p") as RepeatNode).id)
        text("/data/p[${i + 1}]/name", name)
    }

    /** A form that offers nobody twice, and forgets to say that the question itself does not count. */
    private suspend fun nobodyTwice(kind: String = "select1"): FormSession {
        val nodes = "/data/p[./name != '' and not(selected(/data/chosen, ./name))]"
        val form = SmallForm.load(
            SmallForm.xml(
                "<p><name/><friend/></p><chosen/>",
                repeat("p", input("p/name") + choose("p/friend", nodes, kind)),
                bind("chosen", "type=\"string\" calculate=\"join(' ', /data/p/friend)\"")
            )
        )
        return form.open().also { it.meet("Asha", "Babul", "Chitra") }
    }

    private suspend fun FormSession.offered(path: String) =
        question(path).choices.map { if (it.isGone) "${it.value}?" else it.value }

    /** Such an answer could never be given otherwise. The browser app keeps it too. */
    @Test
    fun anAnswerIsNotLostBecauseItsListLeavesOutWhatIsChosen() = runBlocking<Unit> {
        nobodyTwice().use { session ->
            session.one("/data/p[1]/friend", "Babul")
            assertEquals(listOf("Babul"), session.seen("/data/p[1]/friend"))
            assertEquals(listOf("Asha", "Chitra", "Babul"), session.offered("/data/p[1]/friend"))
            assertEquals("others cannot have him", listOf("Asha", "Chitra"), session.offered("/data/p[2]/friend"))
            session.one("/data/p[2]/friend", "Asha")
            session.one("/data/p[1]/friend", "Chitra")
            assertEquals(listOf("Chitra", "Asha"), session.seen("/data/p[1]/friend", "/data/p[2]/friend"))
            assertEquals(listOf("Babul"), session.offered("/data/p[3]/friend"))
            assertTrue("<chosen>Chitra Asha </chosen>" in session.finished().xml)
        }
    }

    @Test
    fun butItIsWhenNobodyHasThatNameAnyMore() = runBlocking<Unit> {
        nobodyTwice("select").use { session ->
            session.several("/data/p[1]/friend", "Babul Chitra")
            session.several("/data/p[2]/friend", "Asha")
            val both = arrayOf("/data/p[1]/friend", "/data/p[2]/friend")
            session.text("/data/p[3]/name", "C")
            assertEquals(listOf("Babul", "Asha"), session.seen(*both))
            assertEquals(listOf("C"), session.offered("/data/p[3]/friend"))
            session.text("/data/p[3]/name", "Chitra")
            assertEquals("the old name counts again", listOf("Babul Chitra", "Asha"), session.seen(*both))
        }
    }

    /** The app must not go round in a circle: each of these two lists is there only while the other is not needed. */
    @Test
    fun listsThatRuleEachOtherOutComeToRest() = runBlocking<Unit> {
        val rows = listOf("two", "three").joinToString("") { "<item><name>$it</name></item>" }
        val form = SmallForm.load(
            SmallForm.xml(
                "<a/><b/>",
                choose("a", "instance('l')/root/item[/data/b = '']") +
                    choose("b", "instance('l')/root/item[/data/a != '']"),
                model = "<instance id=\"l\"><root>$rows</root></instance>"
            )
        )
        form.open().use { session ->
            session.one("a", "two")
            session.one("b", "three")
            assertEquals(listOf("two", "three"), session.seen("a", "b"))
        }
    }
}
