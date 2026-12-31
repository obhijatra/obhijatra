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
import org.junit.Test

/** How many entries there are when what asks for them is not a number. */
class EntryCountTest {
    private val people = "<p><name>Asha</name></p><p><name>Babul</name></p>"

    private suspend fun form(count: String, bind: String): FormDefinition {
        val body = input("n") + input("m") + repeat("p", input("p/name"), "jr:count=\"$count\"")
        return SmallForm.load(SmallForm.xml("<n/><m/><p><name/></p>", body, bind("n", bind)))
    }

    private fun corrected(n: String, mode: SessionMode = SessionMode.EDIT) = SessionOptions(
        mode,
        record = SavedRecord(
            "<data id=\"test\"><n>$n</n><m/>$people<meta><instanceID>uuid:1</instanceID></meta></data>"
        )
    )

    private suspend fun FormSession.people() = find("/data/p") as RepeatNode

    private suspend fun FormSession.names(): List<String?> =
        people().entries.indices.map { question("/data/p[${it + 1}]/name").written }

    private suspend fun FormDefinition.countWith(options: SessionOptions) = open(options).use { it.names().size }

    @Test
    fun aWordInAFieldForNumbersAsksForNoneInEveryRecord() = runBlocking<Unit> {
        for (type in listOf("int", "decimal")) {
            val form = form("/data/n", "type=\"$type\"")
            assertEquals(type, 0, form.countWith(SessionOptions(prefill = mapOf("n" to "two"))))
            val draft = form.open(corrected("two")).use { session ->
                assertEquals(type, emptyList<String>(), session.names())
                assertEquals("nothing is gone for good", 2, session.people().setAside)
                session.save()
            }
            form.open(SessionOptions(SessionMode.EDIT, draft = draft)).use { session ->
                session.answer("/data/n", Answer.Number(2.0))
                assertEquals(type, listOf("Asha", "Babul"), session.names())
            }
        }
    }

    @Test
    fun aWordInAFieldForTextsLeavesTheEntriesThatThereAre() = runBlocking<Unit> {
        val form = form("/data/n", "type=\"string\"")
        assertEquals(1, form.countWith(SessionOptions(prefill = mapOf("n" to "two"))))
        form.open(corrected("two")).use { session ->
            assertEquals(listOf("Asha", "Babul"), session.names())
            session.answer("/data/n", Answer.Text("1"))
            session.answer("/data/n", Answer.Text("one"))
            assertEquals(listOf("Asha"), session.names())
            session.answer("/data/n", null)
            assertEquals(emptyList<String>(), session.names())
        }
    }

    /** What this app and the browser app take for a number has to be the same, or one record has different people. */
    @Test
    fun aNumberIsWhatItIsOnOtherPlatformsToo() = runBlocking<Unit> {
        val written = mapOf(
            "3" to 3, " 3" to 3, "3\u00a0" to 3, "+3" to 3, "003" to 3, "3e0" to 3, "2.5" to 2, "-1" to 0,
            "1d" to null, "1f" to null, "0x1p1" to null, "3,0" to null, "২" to null
        )
        val number = form("/data/n", "type=\"int\"")
        val text = form("/data/n", "type=\"string\"")
        for ((n, asked) in written) {
            assertEquals("\"$n\" as a number", asked ?: 0, number.countWith(corrected(n)))
            assertEquals("\"$n\" as a text", asked ?: 2, text.countWith(corrected(n)))
        }
        assertEquals("no end of people", 0, number.countWith(corrected("Infinity")))
    }

    @Test
    fun aRuleThatGivesAWordAsksForNoneUntilItGivesANumber() = runBlocking<Unit> {
        val rule = "if(/data/m = '', 'not yet', /data/m)"
        val forms = listOf(form("/data/n", "type=\"int\" calculate=\"$rule\""), form(rule, "type=\"string\""))
        for (form in forms) {
            for (options in listOf(SessionOptions(), corrected(""))) {
                form.open(options).use { session ->
                    assertEquals(0, session.names().size)
                    session.answer("/data/m", Answer.Text("2"))
                    assertEquals(2, session.names().size)
                    session.answer("/data/m", null)
                    assertEquals(0, session.names().size)
                }
            }
        }
    }

    @Test
    fun aRecordThatIsOnlyLookedAtShowsWhatIsInIt() = runBlocking<Unit> {
        form("/data/n", "type=\"int\"").open(corrected("two", SessionMode.VIEW)).use { session ->
            assertEquals("two", session.question("/data/n").written)
            assertEquals(listOf("Asha", "Babul"), session.names())
        }
    }
}
