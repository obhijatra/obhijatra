// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.Draft
import io.github.obhijatra.app.engine.api.SavedRecord
import io.github.obhijatra.app.engine.api.SessionMode
import io.github.obhijatra.app.engine.api.SessionOptions
import io.github.obhijatra.app.engine.javarosa.SmallForm.bind
import io.github.obhijatra.app.engine.javarosa.SmallForm.input
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** Whatever way text comes into a record, it is there in the one form in which text is kept. */
class SpellingInRecordsTest {
    /** "Para" with the last consonant as a letter and a dot, and as one letter. */
    private val apart = "\u09AA\u09BE\u09A1\u09BC\u09BE"
    private val whole = "\u09AA\u09BE\u09DC\u09BE"

    private val rows = "<instance id=\"v\"><root><item><name>v1</name><label>One</label><para>$whole</para></item>" +
        "</root></instance>"

    private val select = "<select1 ref=\"/data/v\"><label>v</label>" +
        "<itemset nodeset=\"instance('v')/root/item[para = /data/typed]\"><value ref=\"name\"/><label ref=\"label\"/>" +
        "</itemset></select1>"

    @Test
    fun whatIsTypedScannedOrFilledInIsOneLetter() = runBlocking<Unit> {
        val form = SmallForm.load(
            SmallForm.xml(
                "<typed/><scanned/><given/><v/><same/><long/>",
                input("typed") + input("scanned") + input("given") + select,
                bind("scanned", "type=\"barcode\"") + bind("same", "calculate=\"/data/typed = '$whole'\"") +
                    bind("long", "calculate=\"string-length(/data/typed)\""),
                rows
            )
        )
        form.open(SessionOptions(prefill = mapOf("given" to apart))).use { session ->
            session.answer("typed", Answer.Text(apart))
            session.answer("scanned", Answer.Text(apart))
            for (field in listOf("typed", "scanned", "given")) {
                assertEquals(field, whole, session.question(field).written)
            }
            assertEquals(listOf("v1"), session.question("v").choices.map { it.value })
            val xml = session.finished().xml
            assertTrue(xml, "<same>1</same><long>4</long>" in xml)
        }
    }

    /** The letter and its dot come from two texts, so no text that came in could have put them together. */
    @Test
    fun whatTheFormPutsTogetherIsOneLetterToo() = runBlocking<Unit> {
        val form = SmallForm.load(
            SmallForm.xml(
                "<a/><worked/><first/><follows/><row id=\"\"/>",
                input("a") + input("first") + input("follows") +
                    "<setvalue ref=\"/data/follows\" event=\"xforms-value-changed\" value=\"1\"/>",
                bind("worked", "calculate=\"concat('\u09A1', '\u09BC')\"") +
                    "<bind nodeset=\"/data/row/@id\" calculate=\"concat('\u09A1', '\u09BC')\"/>" +
                    "<setvalue ref=\"/data/first\" event=\"odk-instance-first-load\"" +
                    " value=\"concat('\u09A1', '\u09BC')\"/>"
            )
        )
        form.open().use { session ->
            assertEquals("\u09DC", session.question("first").written)
            for (xml in listOf(session.save().xml, session.finished().xml)) {
                assertTrue(xml, "<worked>\u09DC</worked><first>\u09DC</first>" in xml)
                assertTrue(xml, "<row id=\"\u09DC\">" in xml)
            }
        }
    }

    @Test
    fun aRecordFromBeforeIsCorrectedAsIfItHadBeenTypedNow() = runBlocking<Unit> {
        val form = SmallForm.load(SmallForm.xml("<typed/><v/>", input("typed") + select, model = rows))
        val xml = "<data id=\"test\"><typed>$apart</typed><v>v1</v><meta><instanceID>uuid:1</instanceID></meta></data>"
        val ways = listOf(
            SessionOptions(SessionMode.EDIT, record = SavedRecord(xml)),
            SessionOptions(draft = Draft(xml))
        )
        for (options in ways) {
            form.open(options).use { session ->
                assertEquals(whole, session.question("typed").written)
                assertEquals(listOf("v1" to false), session.question("v").choices.map { it.value to it.isGone })
                assertFalse("\u09BC" in session.finished().xml)
            }
        }
    }
}
