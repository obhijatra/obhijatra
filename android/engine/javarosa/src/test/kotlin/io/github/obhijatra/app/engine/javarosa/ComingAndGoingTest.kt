// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.FinaliseResult
import io.github.obhijatra.app.engine.api.FormDefinition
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

/** What becomes of an answer outside a repeat, when an entry that comes or goes changes the list it is from. */
class ComingAndGoingTest {
    private val sizes = "<instance id=\"l\"><root>" +
        listOf("one" to 1, "few" to 3, "many" to 99)
            .joinToString("") { (name, most) -> "<item><name>$name</name><most>$most</most></item>" } +
        "</root></instance>"

    private fun choose(name: String, nodes: String) = "<select1 ref=\"/data/$name\"><label>$name</label>" +
        "<itemset nodeset=\"$nodes\"><value ref=\"name\"/><label ref=\"name\"/></itemset></select1>"

    /** How large the household is has to fit the number of people in it. */
    private suspend fun household(count: String = "", asked: String = ""): FormDefinition = SmallForm.load(
        SmallForm.xml(
            "<m>1</m><ask/><p><name/></p><n/><size/>",
            input("m") + input("ask") + repeat("p", input("p/name"), count) +
                choose("size", "instance('l')/root/item[most &gt;= /data/n]"),
            bind("m", "type=\"int\"") + bind("n", "type=\"int\" calculate=\"count(/data/p)\"") +
                bind("size", "type=\"string\" required=\"true()\" $asked"),
            sizes
        )
    )

    private suspend fun FormSession.people() = find("/data/p") as RepeatNode

    /** The answer and what is offered, with a question mark for what is no longer in the list. */
    private suspend fun FormSession.size(): Pair<String?, List<String>> {
        val question = question("size")
        return question.written to question.choices.map { if (it.isGone) "${it.value}?" else it.value }
    }

    private val asksAgain = null to listOf("few", "many")

    @Test
    fun aNewPersonAsksAgainForWhatIsNoLongerRight() = runBlocking<Unit> {
        household().open().use { session ->
            session.answer("size", Answer.One("one"))
            session.addEntry(session.people().id)
            assertEquals(asksAgain, session.size())
            assertTrue(session.finalise() is FinaliseResult.Problems)
            session.removeEntry(session.people().entries[1].id)
            assertEquals("one" to listOf("one", "few", "many"), session.size())
        }
    }

    @Test
    fun soDoNewPeopleWhomANumberBrings() = runBlocking<Unit> {
        household("jr:count=\"/data/m\"").open().use { session ->
            session.answer("size", Answer.One("one"))
            session.answer("m", Answer.Number(2.0))
            assertEquals(asksAgain, session.size())
            session.answer("m", Answer.Number(1.0))
            assertEquals("one" to listOf("one", "few", "many"), session.size())
        }
    }

    @Test
    fun undoAsksAgainForWhatIsNoLongerRight() = runBlocking<Unit> {
        household().open().use { session ->
            session.addEntry(session.people().id)
            val removal = session.removeEntry(session.people().entries[1].id).removal
            session.answer("size", Answer.One("one"))
            session.putBack(removal)
            assertEquals(asksAgain, session.size())
            assertTrue(session.finalise() is FinaliseResult.Problems)
        }
    }

    @Test
    fun soDoPeopleWhomANumberBringsBack() = runBlocking<Unit> {
        household("jr:count=\"/data/m\"").open().use { session ->
            session.answer("m", Answer.Number(2.0))
            session.answer("m", Answer.Number(1.0))
            session.answer("size", Answer.One("one"))
            session.answer("m", Answer.Number(2.0))
            assertEquals(asksAgain, session.size())
        }
    }

    /** What a draft holds for a question that does not apply yet has nothing to do with who is taken out meanwhile. */
    @Test
    fun anAnswerThatWaitsForItsQuestionIsKeptThoughSomebodyLeaves() = runBlocking<Unit> {
        val form = household(asked = "relevant=\"/data/ask != 'no'\"")
        val draft = form.open().use { session ->
            session.answer("size", Answer.One("one"))
            session.answer("ask", Answer.Text("no"))
            session.addEntry(session.people().id)
            session.addEntry(session.people().id)
            session.save()
        }
        form.open(SessionOptions(draft = draft)).use { session ->
            session.removeEntry(session.people().entries[2].id)
            session.answer("ask", null)
            assertEquals("one" to listOf("few", "many", "one?"), session.size())
        }
    }
}
