// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.FormSession
import io.github.obhijatra.app.engine.api.RepeatNode
import io.github.obhijatra.app.engine.javarosa.SmallForm.input
import io.github.obhijatra.app.engine.javarosa.SmallForm.repeat
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Test

/** An entry that is taken out by mistake takes answers elsewhere with it, and undo brings back every one of them. */
class UndoTest {
    private fun select(name: String, nodes: String, value: String, kind: String = "select1", more: String = "") =
        "<$kind ref=\"/data/$name\"><label>$name</label><itemset nodeset=\"$nodes\"><value ref=\"$value\"/>" +
            "<label ref=\"$value\"/></itemset>$more</$kind>"

    private suspend fun FormSession.text(path: String, text: String) = answer(path, Answer.Text(text))

    private suspend fun FormSession.written(vararg paths: String) = paths.map { question(it).written }

    private suspend fun FormSession.people() = find("/data/p") as RepeatNode

    /** Who leaves takes the team along, and without a team the list of those who come is empty. */
    @Test
    fun anAnswerThatLostItsChoicesOneAfterTheOtherIsWholeAgain() = runBlocking<Unit> {
        val form = SmallForm.load(
            SmallForm.xml(
                "<p><name/><team/></p><coming/><team/>",
                repeat("p", input("p/name") + input("p/team")) +
                    select("coming", "/data/p[./name != '' and /data/team != '']", "name", "select") +
                    select("team", "/data/p[./team != '']", "team")
            )
        )
        form.open().use { session ->
            session.addEntry(session.people().id)
            session.text("/data/p[1]/name", "Asha")
            session.text("/data/p[1]/team", "red")
            session.text("/data/p[2]/name", "Babul")
            session.answer("team", Answer.One("red"))
            session.answer("coming", Answer.Several(listOf("Asha", "Babul")))
            val removal = session.removeEntry(session.people().entries[0].id).removal
            assertEquals(listOf(null, null), session.written("coming", "team"))
            session.putBack(removal)
            assertEquals(listOf("Asha Babul", "red"), session.written("coming", "team"))
        }
    }

    /** Nobody answers when a list loses a choice, so it sets nothing off: see `triggers.json`. */
    @Test
    fun whatTheFormClearsWithAnAnswerStaysWhenOnlyTheListLosesIt() = runBlocking<Unit> {
        val clear = "<setvalue ref=\"/data/why\" event=\"xforms-value-changed\"/>"
        val form = SmallForm.load(
            SmallForm.xml(
                "<p><name/></p><head/><why/>",
                repeat("p", input("p/name")) + input("why") +
                    select("head", "/data/p[./name != '']", "name", more = clear)
            )
        )
        form.open().use { session ->
            session.text("/data/p[1]/name", "Asha")
            session.answer("head", Answer.One("Asha"))
            session.text("why", "She has the land")
            val removal = session.removeEntry(session.people().entries[0].id).removal
            assertEquals(listOf(null, "She has the land"), session.written("head", "why"))
            session.putBack(removal)
            assertEquals(listOf("Asha", "She has the land"), session.written("head", "why"))

            val again = session.removeEntry(session.people().entries[0].id).removal
            session.text("why", "Nobody else is there")
            session.putBack(again)
            assertEquals("said anew since", listOf("Asha", "Nobody else is there"), session.written("head", "why"))
        }
    }
}
