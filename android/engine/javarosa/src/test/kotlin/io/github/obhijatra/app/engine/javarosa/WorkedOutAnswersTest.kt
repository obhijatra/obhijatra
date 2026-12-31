// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.FormDefinition
import io.github.obhijatra.app.engine.api.FormSession
import io.github.obhijatra.app.engine.api.SavedRecord
import io.github.obhijatra.app.engine.api.SessionMode
import io.github.obhijatra.app.engine.api.SessionOptions
import io.github.obhijatra.app.engine.javarosa.SmallForm.bind
import io.github.obhijatra.app.engine.javarosa.SmallForm.input
import io.github.obhijatra.app.engine.javarosa.SmallForm.repeat
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Test

/** What becomes of an answer that the form works out by itself, when its list does not have it. */
class WorkedOutAnswersTest {
    /** Each has the group that the form works out for them, as long as it is open to their number. */
    private suspend fun groups(): FormDefinition = SmallForm.load(
        SmallForm.xml(
            "<least>0</least><p><name/><group/><words/></p><n/>",
            input("least") + repeat("p", input("p/name") + GROUP + input("p/words")) + input("n"),
            bind("least", "type=\"int\"") +
                bind("p/group", "type=\"string\" readonly=\"true()\" calculate=\"../name\"") +
                bind("p/words", "type=\"string\" calculate=\"concat('in ', if(../group = '', '-', ../group))\"") +
                bind("n", "type=\"int\" calculate=\"count(/data/p[group != ''])\""),
            "<instance id=\"l\"><root><item><name>one</name><size>1</size></item>" +
                "<item><name>many</name><size>9</size></item></root></instance>"
        )
    )

    private fun record(people: Int, name: String) =
        (1..people).joinToString("", "<data id=\"test\" version=\"1\"><least>0</least>", "</data>") {
            "<p><name>$name</name><group>$name</group><words>in $name</words></p>"
        }

    private suspend fun FormSession.said(person: Int): List<String?> =
        listOf("/data/p[$person]/group", "/data/p[$person]/words", "/data/n").map { question(it).written }

    /** Few are corrected one after the other, and many together. */
    @Test
    fun itGoesAndComesWithItsListForAnyNumberOfPeople() = runBlocking<Unit> {
        val form = groups()
        for (people in listOf(3, 45)) {
            val options = SessionOptions(mode = SessionMode.EDIT, record = SavedRecord(record(people, "one")))
            form.open(options).use { session ->
                repeat(2) {
                    session.answer("least", Answer.Number(2.0))
                    assertEquals("$people people", listOf(null, "in -", "0"), session.said(people))
                    session.answer("least", Answer.Number(0.0))
                    assertEquals("$people people", listOf("one", "in one", "$people"), session.said(people))
                }
            }
        }
    }

    /** What a finished record says is another matter: it was right when it was finished. */
    @Test
    fun itStaysInAFinishedRecordWhoseListHasLostItSince() = runBlocking<Unit> {
        val options = SessionOptions(mode = SessionMode.EDIT, record = SavedRecord(record(1, "few")))
        groups().open(options).use { session ->
            assertEquals(listOf("few", "in few", "1"), session.said(1))
            assertEquals(listOf(false, false, true), session.question("/data/p[1]/group").choices.map { it.isGone })
        }
    }

    private companion object {
        const val GROUP = "<select1 ref=\"/data/p/group\"><label>group</label>" +
            "<itemset nodeset=\"instance('l')/root/item[size &gt; /data/least]\">" +
            "<value ref=\"name\"/><label ref=\"name\"/></itemset></select1>"
    }
}
