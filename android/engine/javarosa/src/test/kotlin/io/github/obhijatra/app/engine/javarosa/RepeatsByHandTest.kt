// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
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

/**
 * A repeat within a repeat as forms written by hand have it. The tools that make forms write a template
 * (`jr:template`) for each repeat, and that of the inner one within that of the outer one; nothing else does.
 */
class RepeatsByHandTest {
    private val template = " jr:template=\"\""

    private fun household(inside: String, name: String = "", mark: String = "") =
        "<hh$mark><name>$name</name><n/>$inside</hh>"

    private fun member(name: String = "", mark: String = "") = "<m$mark><name>$name</name></m>"

    private suspend fun load(record: String, count: String = ""): FormDefinition = SmallForm.load(
        SmallForm.xml(
            record,
            repeat("hh", input("hh/name") + input("hh/n") + repeat("hh/m", input("hh/m/name"), count)),
            bind("hh/n", "type=\"int\"")
        )
    )

    private suspend fun FormSession.repeat(path: String) = find(path) as RepeatNode

    /** `H: P Q, : R` for two households with the names of their members. */
    private suspend fun FormSession.all(): String = repeat("/data/hh").entries.indices.map { i ->
        val members = repeat("/data/hh[${i + 1}]/m").entries.indices.map { j ->
            question("/data/hh[${i + 1}]/m[${j + 1}]/name").written.orEmpty().ifEmpty { "-" }
        }
        (question("/data/hh[${i + 1}]/name").written.orEmpty() + ":" + members.joinToString("") { " $it" })
    }.joinToString()

    /** As it opens, with one more household, and with one more member of that. */
    private suspend fun steps(record: String): List<String> = load(record).open().use { session ->
        val seen = arrayListOf(session.all())
        session.addEntry(session.repeat("/data/hh").id)
        seen += session.all()
        session.addEntry(session.repeat("/data/hh[2]/m").id)
        seen += session.all()
        val draft = session.save()
        load(record).open(SessionOptions(draft = draft)).use { assertEquals("as a draft", seen.last(), it.all()) }
        seen
    }

    @Test
    fun aNewEntryHasTheEntriesWithinItThatTheFormGivesTheFirst() = runBlocking<Unit> {
        val forms = mapOf(
            // Without any template the values are those of the first household alone.
            household(member("P"), "H") to listOf("H: P", "H: P, : -", "H: P, : - -"),
            household(member() + member()) to listOf(": - -", ": - -, : - -", ": - -, : - - -"),
            // With one for the household only, or for both and an entry beside.
            household(member("P"), "H", template) + household(member("Q"), "I") to
                listOf("I: Q", "I: Q, H: P", "I: Q, H: P -"),
            household(member("T", template) + member("P"), "H", template) + household(member("Q"), "I") to
                listOf("I: Q", "I: Q, H: P", "I: Q, H: P T"),
            // As the tools write it: the template says that there are none.
            household(member(mark = template), mark = template) + household(member()) to
                listOf(": -", ": -, :", ": -, : -")
        )
        assertEquals(forms.values.toList(), forms.keys.map { steps(it) })
    }

    @Test
    fun aTemplateThatStandsElsewhereIsFound() = runBlocking<Unit> {
        val forms = mapOf(
            // In an entry it is an entry as well, as in the browser app.
            household(member("T", template), "H") to listOf("H: T", "H: T, :", "H: T, : -"),
            household(member("T", template) + member("P"), "H") to listOf("H: T P", "H: T P, : -", "H: T P, : - -"),
            household(member(), mark = template) + household(member(mark = template)) to
                listOf(": -", ": -, : -", ": -, : - -"),
            // Only in the template of the household, or not there at all.
            household(member(), mark = template) + household("") to listOf(":", ":, : -", ":, : - -"),
            household("", mark = template) + household(member(mark = template)) to listOf(": -", ": -, :", ": -, : -")
        )
        assertEquals(forms.values.toList(), forms.keys.map { steps(it) })
    }

    @Test
    fun aNumberAsksForAsManyInAllOfThem() = runBlocking<Unit> {
        val records = listOf(
            household(member()),
            household(member(mark = template)),
            household(member(mark = template) + member()),
            household(member(), mark = template) + household(""),
            household(member(mark = template), mark = template) + household(member())
        )
        for (record in records) {
            load(record, "jr:count=\"/data/hh/n\"").open().use { session ->
                assertEquals(record, ":", session.all())
                session.addEntry(session.repeat("/data/hh").id)
                for (number in listOf(2, 1, 3)) {
                    session.answer("/data/hh[2]/n", Answer.Number(number.toDouble()))
                    assertEquals(record, ":, :" + " -".repeat(number), session.all())
                }
                assertTrue(session.finished().xml.contains("<n>3</n><m><name></name></m><m>"))
            }
        }
    }

    /** A group around nothing but the repeat, as the tools write it: a new household has an empty group. */
    @Test
    fun aGroupWithNothingButARepeatInItGetsItsFirstEntryFromThePerson() = runBlocking<Unit> {
        fun household(mark: String) = "<hh$mark><name/><g><m$mark><name/></m></g></hh>"
        val inner = "<group ref=\"/data/hh/g\">${repeat("hh/g/m", input("hh/g/m/name"))}</group>"
        val xml = SmallForm.xml(household(template) + household(""), repeat("hh", input("hh/name") + inner))
        SmallForm.load(xml).open().use { session ->
            session.addEntry(session.repeat("/data/hh").id)
            assertEquals(0, session.repeat("/data/hh[2]/g/m").entries.size)
            session.addEntry(session.repeat("/data/hh[2]/g/m").id)
            session.answer("/data/hh[2]/g/m[1]/name", Answer.Text("Asha"))
            assertTrue(session.finished().xml.contains("<g><m><name>Asha</name></m></g>"))
        }
    }

    /** First answers are written into the entries within a new one too. */
    @Test
    fun firstAnswersReachTheEntriesWithinANewOne() = runBlocking<Unit> {
        val today = "<setvalue ref=\"/data/hh/m/name\" event=\"odk-new-repeat\" value=\"concat('of ', ../../name)\"/>"
        val named = "<setvalue ref=\"/data/hh/name\" event=\"odk-new-repeat\" value=\"'New'\"/>"
        val body = repeat("hh", named + input("hh/name") + input("hh/n") + repeat("hh/m", today + input("hh/m/name")))
        SmallForm.load(SmallForm.xml(household(member()), body)).open().use { session ->
            session.addEntry(session.repeat("/data/hh").id)
            assertEquals(": -, New: of New", session.all())
        }
    }
}
