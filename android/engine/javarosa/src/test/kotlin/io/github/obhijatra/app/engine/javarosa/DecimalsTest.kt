// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.Draft
import io.github.obhijatra.app.engine.api.NoteNode
import io.github.obhijatra.app.engine.api.SavedRecord
import io.github.obhijatra.app.engine.api.SessionEvent
import io.github.obhijatra.app.engine.api.SessionMode
import io.github.obhijatra.app.engine.api.SessionOptions
import io.github.obhijatra.app.engine.javarosa.SmallForm.bind
import io.github.obhijatra.app.engine.javarosa.SmallForm.input
import io.github.obhijatra.app.engine.javarosa.SmallForm.repeat
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** Numbers in fields that take decimals: `5.0` in the record and `5` for people and for rules. */
class DecimalsTest {
    private val price = bind("price", "type=\"decimal\"") + bind("text", "calculate=\"concat('Tk ', /data/price)\"")

    @Test
    fun aRecordHasThemAsEveryProgramWritesThem() {
        val expected = mapOf(
            5.0 to "5.0",
            -20.0 to "-20.0",
            0.0 to "0.0",
            2.5 to "2.5",
            1e7 to "10000000.0",
            0.0005 to "0.0005",
            Double.NaN to "NaN",
            Double.POSITIVE_INFINITY to "Infinity"
        )
        for ((number, text) in expected) assertEquals(text, Values.decimal(number))
    }

    @Test
    fun aDraftAndACorrectionKeepThem() = runBlocking<Unit> {
        val form = SmallForm.load(SmallForm.xml("<price/><text/>", input("price"), price))
        var draft: Draft? = null
        form.open().use { session ->
            session.answer("price", Answer.Number(5.0))
            draft = session.save()
        }
        var record = ""
        form.open(SessionOptions(draft = draft)).use { session ->
            assertEquals(Answer.Number(5.0), session.question("price").answer)
            record = session.finished().xml
        }
        val again = SessionOptions(SessionMode.EDIT, record = SavedRecord(record))
        for (xml in listOf(record, form.open(again).use { it.finished().xml })) {
            assertTrue(xml, "<price>5.0</price><text>Tk 5</text>" in xml)
        }
    }

    /** Somebody typed them so in another program, and nobody has changed them. */
    @Test
    fun aNumberFromElsewhereStaysInItsOwnWords() = runBlocking<Unit> {
        val form = SmallForm.load(SmallForm.xml("<price/><text/>", input("price"), price))
        for ((given, words) in mapOf("12.50" to "12.5", "007" to "7", "5" to "5", "1.0E7" to "10000000")) {
            val record = SavedRecord("<data id=\"test\"><price>$given</price><meta/></data>")
            form.open(SessionOptions(SessionMode.EDIT, record = record)).use { session ->
                val xml = session.finished().xml
                val kept = if (given == "5") "5.0" else given
                assertTrue(xml, "<price>$kept</price><text>Tk $words</text>" in xml)
            }
        }
    }

    @Test
    fun theSameNumberAgainIsNoOtherAnswer() = runBlocking<Unit> {
        val events = ArrayList<SessionEvent>()
        val form = SmallForm.load(SmallForm.xml("<price/><text/>", input("price"), price))
        form.open(SessionOptions(onEvent = events::add)).use { session ->
            repeat(2) { session.answer("price", Answer.Number(5.0)) }
        }
        assertEquals(1, events.count { it is SessionEvent.Changed })
    }

    @Test
    fun whatIsWorkedOutIsWrittenLikeWhatIsTyped() = runBlocking<Unit> {
        val form = SmallForm.load(
            SmallForm.xml(
                "<a/><total/><shown/>",
                input("a") + input("shown"),
                bind("a", "type=\"int\"") + bind("total", "type=\"decimal\" calculate=\"/data/a * 1.5\"") +
                    bind("shown", "type=\"decimal\" readonly=\"true()\" calculate=\"/data/total + 1\"")
            )
        )
        form.open().use { session ->
            for ((a, total, shown) in listOf(Triple(2.0, "3.0", "4"), Triple(3.0, "4.5", "5.5"))) {
                session.answer("a", Answer.Number(a))
                val xml = session.finished().xml
                assertTrue(xml, "<total>$total</total><shown>${Values.decimal(shown.toDouble())}</shown>" in xml)
                assertEquals(shown, (session.find("shown") as NoteNode).value)
            }
        }
    }

    /** People are not asked to choose between 5.0 and 12.5 taka, and a rule compares with what they see. */
    @Test
    fun choicesFromEntriesReadAsPeopleTypedThem() = runBlocking<Unit> {
        val select = "<select1 ref=\"/data/one\"><label>one</label>" +
            "<itemset nodeset=\"/data/p[./price != '']\"><value ref=\"price\"/><label ref=\"price\"/></itemset></select1>"
        val form = SmallForm.load(
            SmallForm.xml(
                "<p><price/></p><one/><is_five/>",
                repeat("p", input("p/price")) + select,
                bind("p/price", "type=\"decimal\"") + bind("is_five", "calculate=\"/data/one = '5'\"")
            )
        )
        var draft = form.open().use { session ->
            session.answer("/data/p[1]/price", Answer.Number(5.0))
            session.answer("one", Answer.One("5"))
            session.save()
        }
        form.open(SessionOptions(draft = draft)).use { session ->
            val one = session.question("one")
            assertEquals(
                listOf(Triple("5", "5", false)),
                one.choices.map { Triple(it.value, it.label.plain, it.isGone) }
            )
            val xml = session.finished().xml
            assertTrue(xml, "<price>5.0</price></p><one>5</one><is_five>1</is_five>" in xml)
        }
    }
}
