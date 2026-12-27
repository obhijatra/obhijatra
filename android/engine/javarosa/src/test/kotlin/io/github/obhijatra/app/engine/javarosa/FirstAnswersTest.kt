// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.FormErrorCode
import io.github.obhijatra.app.engine.api.FormSession
import io.github.obhijatra.app.engine.api.RepeatNode
import io.github.obhijatra.app.engine.api.SessionOptions
import io.github.obhijatra.app.engine.javarosa.SmallForm.bind
import io.github.obhijatra.app.engine.javarosa.SmallForm.input
import io.github.obhijatra.app.engine.javarosa.SmallForm.repeat
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** What the form writes by itself when a record or an entry begins. The shared cases have more of it. */
class FirstAnswersTest {
    private fun first(name: String, value: String, event: String = "odk-instance-first-load"): String =
        "<setvalue ref=\"/data/$name\" event=\"$event\" value=\"$value\"/>"

    private suspend fun FormSession.written(path: String): String? = question(path).written

    @Test
    fun itCanComeFromACalculationThatNothingSetsOff() = runBlocking<Unit> {
        val form = SmallForm.load(
            SmallForm.xml(
                "<code/><copy/><hh><nr/><copy/></hh>",
                input("copy") + repeat("hh", input("hh/copy") + first("hh/copy", "../nr", "odk-new-repeat")),
                bind("code", "type=\"string\" calculate=\"concat('a', 1)\"") + first("copy", "/data/code") +
                    bind("hh/nr", "type=\"string\" calculate=\"concat('hh', position(..))\"") +
                    first("hh/copy", "../nr")
            )
        )
        form.open().use { session ->
            session.addEntry((session.find("/data/hh") as RepeatNode).id)
            val copies = listOf("copy", "/data/hh[1]/copy", "/data/hh[2]/copy").map { session.written(it) }
            assertEquals(listOf("a1", "hh1", "hh2"), copies)
        }
    }

    @Test
    fun whatIsHiddenLeavesNoTraceBesideThem() = runBlocking<Unit> {
        val form = SmallForm.load(
            SmallForm.xml(
                "<ask/><secret>7</secret><plus/><next/><seen/><visible/>",
                listOf("ask", "secret", "next", "visible").joinToString("", transform = ::input),
                bind("ask", "type=\"string\"") +
                    bind("secret", "type=\"int\" relevant=\"/data/ask = 'yes'\"") +
                    bind("plus", "type=\"int\"") + first("plus", "1") +
                    bind("next", "type=\"int\"") + first("next", "/data/secret + /data/plus") +
                    bind("seen", "type=\"string\" calculate=\"concat('[', /data/secret, '-', /data/plus, ']')\"") +
                    bind("visible", "type=\"string\" relevant=\"/data/plus = 1 and /data/secret = 7\"")
            )
        )
        form.open().use { session ->
            assertEquals("8", session.written("next"))
            assertFalse(session.question("secret").isRelevant)
            assertFalse(session.question("visible").isRelevant)
            assertTrue("<next>8</next><seen>[-1]</seen></data>" in session.finished().xml.replace(META, ""))
            session.answer("ask", Answer.Text("yes"))
            assertTrue(session.question("visible").isRelevant)
        }
    }

    @Test
    fun whatIsWrittenEachTimeAlsoReadsWhatADraftHides() = runBlocking<Unit> {
        val form = SmallForm.load(
            SmallForm.xml(
                "<ask/><name/><last/>",
                input("ask") + input("name") + input("last"),
                bind("name", "type=\"string\" relevant=\"/data/ask = 'yes'\"") +
                    bind("last", "type=\"string\" relevant=\"/data/ask = 'yes'\"") +
                    first("last", "concat(/data/last, /data/name)", "odk-instance-load")
            )
        )
        var draft = form.open().use { session ->
            session.answer("ask", Answer.Text("yes"))
            session.answer("name", Answer.Text("x"))
            session.answer("ask", Answer.Text("no"))
            session.save()
        }
        repeat(2) { draft = form.open(SessionOptions(draft = draft)).use { it.save() } }
        form.open(SessionOptions(draft = draft)).use { session ->
            assertNull(session.written("last"))
            session.answer("ask", Answer.Text("yes"))
            assertEquals("xxx", session.written("last"))
        }
    }

    @Test
    fun aFieldThatIsWorkedOutKeepsToItsCalculation() = runBlocking<Unit> {
        val form = SmallForm.load(
            SmallForm.xml(
                "<n>2</n><twice/>",
                input("n"),
                bind("n", "type=\"int\"") + bind("twice", "type=\"int\" calculate=\"/data/n * 2\"") +
                    first("twice", "9")
            )
        )
        form.open().use { assertTrue("<twice>4</twice>" in it.finished().xml) }
    }

    @Test
    fun aRuleWithoutEndDoesNotLeaveTheNextRecordOpenToView() = runBlocking<Unit> {
        val endless = "count(instance('l')/root/item[count(instance('l')/root/item[" +
            "count(instance('l')/root/item[name != label]) &gt; 0]) &gt; 0])"
        val rows = (1..3_000).joinToString("") { "<item><name>$it</name><label>L$it</label></item>" }
        val form = SmallForm.load(
            SmallForm.xml(
                "<go/><secret>7</secret><shown/>",
                input("go") + input("secret"),
                bind("go", "type=\"string\"") + bind("secret", "type=\"int\" relevant=\"/data/go = 'yes'\"") +
                    first("shown", "if(/data/go = 'slow', $endless, 'quick')"),
                "<instance id=\"l\"><root>$rows</root></instance>"
            )
        )
        val slow = SessionOptions(prefill = mapOf("go" to "slow"))
        assertEquals(FormErrorCode.RULE_TOO_SLOW, refusal { form.open(slow) }.code)
        form.open().use { assertFalse(it.question("secret").isRelevant) }
    }

    @Test
    fun manyEntriesWithFirstAnswersTakeNoLongTime() = runBlocking<Unit> {
        val names = (1..5).map { "p/q$it" }
        val form = SmallForm.load(
            SmallForm.xml(
                "<n/><p>${(1..5).joinToString("") { "<q$it/>" }}<more>1</more></p><sum/>",
                input("n") + repeat(
                    "p",
                    names.joinToString("", transform = ::input) +
                        names.joinToString("") { first(it, "1 + 1", "odk-instance-first-load odk-new-repeat") },
                    "jr:count=\"/data/n\""
                ),
                bind("n", "type=\"int\"") + names.joinToString("") { bind(it, "type=\"int\"") } +
                    bind("p/more", "type=\"int\" relevant=\"../q1 &gt; 2\"") +
                    bind("sum", "type=\"int\" calculate=\"sum(/data/p/q1)\"")
            )
        )
        form.open().use { session ->
            val started = System.nanoTime()
            session.answer("n", Answer.Number(300.0))
            val seconds = (System.nanoTime() - started) / 1e9
            assertEquals("600", session.finished().xml.substringAfter("<sum>").substringBefore("</sum>"))
            assertTrue("It took $seconds s", seconds < 20)
            Evidence.write(
                "first-answers",
                listOf(
                    "300 entries at once with five first answers each, a total and a hidden question: %.0f ms".format(
                        seconds * 1000
                    )
                )
            )
        }
    }

    /** Each looked for the one who was chosen among all of them, and the number was refused as a rule too slow. */
    @Test
    fun aThousandPeopleWhoComeAtOnceAreLookedThroughOnce() = runBlocking<Unit> {
        val eldest = "<select1 ref=\"/data/eldest\"><label>eldest</label>" +
            "<itemset nodeset=\"/data/p[./age &gt; 15]\"><value ref=\"name\"/><label ref=\"name\"/></itemset></select1>"
        val form = SmallForm.load(
            SmallForm.xml(
                "<n/><p><name/><age/></p><eldest/>",
                input("n") + repeat(
                    "p",
                    input("p/name") + input("p/age") +
                        first("p/name", "concat('P', position(..))", "odk-instance-first-load odk-new-repeat"),
                    "jr:count=\"/data/n\""
                ) + eldest,
                bind("n", "type=\"int\"") + bind("p/age", "type=\"int\"")
            )
        )
        form.open().use { session ->
            session.answer("n", Answer.Number(1.0))
            session.answer("/data/p[1]/age", Answer.Number(70.0))
            session.answer("eldest", Answer.One("P1"))
            val started = System.nanoTime()
            session.answer("n", Answer.Number(1000.0))
            val seconds = (System.nanoTime() - started) / 1e9
            assertEquals("P1000", session.written("/data/p[1000]/name"))
            assertEquals("P1", session.written("eldest"))
            assertTrue("It took $seconds s", seconds < 2)
        }
    }

    private companion object {
        val META = Regex("<meta>.*</meta>")
    }
}
