// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.CalculationError
import io.github.obhijatra.app.engine.api.FormErrorCode
import io.github.obhijatra.app.engine.api.FormFiles
import io.github.obhijatra.app.engine.api.RepeatNode
import io.github.obhijatra.app.engine.api.SavedRecord
import io.github.obhijatra.app.engine.api.SessionMode
import io.github.obhijatra.app.engine.api.SessionOptions
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** Forms made to do harm, or by mistake: none may stop the app, fill its memory or reach for its files. */
class HostileFormsTest {
    private fun secondsOf(work: () -> Unit): Long {
        val started = System.nanoTime()
        work()
        return TimeUnit.NANOSECONDS.toSeconds(System.nanoTime() - started)
    }

    /** Looks through a list of 3,000 rows once for each row, and that once for each row again. */
    private val endless = "count(instance('l')/root/item[count(instance('l')/root/item[" +
        "count(instance('l')/root/item[name != label]) &gt; 0]) &gt; 0])"
    private val list = "<instance id=\"l\"><root>" +
        (1..3_000).joinToString("") { "<item><name>$it</name><label>L$it</label></item>" } + "</root></instance>"

    @Test
    fun aRuleWithoutEndStopsTheFormFromOpeningButNotTheApp() = runBlocking<Unit> {
        val form = SmallForm.load(
            SmallForm.xml(
                "<name/><c/>",
                SmallForm.input("name"),
                SmallForm.bind("c", "type=\"string\" calculate=\"$endless\""),
                list
            )
        )
        val seconds = secondsOf {
            runBlocking { assertEquals(FormErrorCode.RULE_TOO_SLOW, refusal { form.open() }.code) }
        }
        assertTrue("It took $seconds s", seconds in 4..8)
        SmallForm.load(TestForms.consent).open().close()
    }

    @Test
    fun anAnswerThatSetsOffARuleWithoutEndIsTakenBack() = runBlocking<Unit> {
        val xml = SmallForm.xml(
            "<n/><twice/><c/><more/>",
            SmallForm.input("n") + SmallForm.input("more"),
            SmallForm.bind("n", "type=\"int\"") +
                SmallForm.bind("twice", "type=\"int\" calculate=\"/data/n * 2\"") +
                SmallForm.bind("c", "type=\"string\" calculate=\"if(/data/twice &gt; 10, $endless, 'fine')\"") +
                SmallForm.bind("more", "type=\"string\" relevant=\"/data/twice &gt; 6\""),
            list
        )
        SmallForm.load(xml).open().use { session ->
            session.answer("n", Answer.Number(4.0))
            assertEquals(FormErrorCode.RULE_TOO_SLOW, refusal { session.answer("n", Answer.Number(6.0)) }.code)
            assertEquals("4", session.question("n").written)
            session.answer("more", Answer.Text("x"))
            assertTrue("<n>4</n><twice>8</twice><c>fine</c><more>x</more>" in session.finished().xml)
        }
    }

    @Test
    fun textsThatDoubleAgainAndAgainStayShort() = runBlocking<Unit> {
        val names = (1..60).map { "t$it" }
        val rules = names.zipWithNext { before, name ->
            SmallForm.bind(name, "type=\"string\" calculate=\"concat(/data/$before, /data/$before)\"")
        }
        val xml = SmallForm.xml(
            names.joinToString("") { "<$it/>" },
            SmallForm.input("t1"),
            rules.joinToString("")
        )
        SmallForm.load(xml).open().use { session ->
            session.answer("t1", Answer.Text("0123456789"))
            val record = session.finished()
            assertTrue(record.xml.length < 1_000_000)
            assertEquals("/data/t16", record.errors.first().path)
            assertTrue(record.errors.first().reason, "longer than" in record.errors.first().reason)
        }
    }

    @Test
    fun countedRepeatsWithinCountedRepeatsStopAtSomePoint() = runBlocking<Unit> {
        val inner = "<repeat nodeset=\"/data/a/b\" jr:count=\"1000\">${SmallForm.input("a/b/x")}</repeat>"
        val xml = SmallForm.xml("<a><b><x/></b></a>", SmallForm.repeat("a", inner, "jr:count=\"1000\""))
        SmallForm.load(xml).open().use { session ->
            val entries = Regex("<x>").findAll(session.save().xml).count()
            assertTrue("$entries entries", entries in 1_000..Entries.MOST_IN_ALL)
        }
    }

    /** Each new entry brings those that the form has in the first one. */
    @Test
    fun entriesThatBringOthersWithThemStopThereToo() = runBlocking<Unit> {
        val body = SmallForm.input("n") +
            SmallForm.repeat("a", SmallForm.repeat("a/b", SmallForm.input("a/b/x")), "jr:count=\"/data/n\"")
        val xml =
            SmallForm.xml("<n>1000</n><a>${"<b><x/></b>".repeat(100)}</a>", body, SmallForm.bind("n", "type=\"int\""))
        SmallForm.load(xml).open().use { session ->
            val entries = Regex("<x>").findAll(session.save().xml).count()
            assertTrue("$entries entries", entries in 9_000..Entries.MOST_IN_ALL)
        }
    }

    @Test
    fun groupsThatAreThereSeveralTimesDoNotMultiplyWithEveryLevel() = runBlocking<Unit> {
        val levels = 12
        val record = (1..levels).fold("<x/>") { inside, level -> "<r$level><g/><g/><g/><g>$inside</g></r$level>" }
        val places = (1..levels).runningFold("") { place, i -> "$place/r${levels + 1 - i}/g" }.drop(1)
        val body = places.map { it.removePrefix("/").removeSuffix("/g") }.asReversed()
            .fold(SmallForm.input("${places.last().drop(1)}/x")) { inside, place -> SmallForm.repeat(place, inside) }
        val started = System.nanoTime()
        SmallForm.load(SmallForm.xml(record, body)).open().close()
        val seconds = (System.nanoTime() - started) / 1e9
        assertTrue("$seconds s", seconds < 10)
    }

    @Test
    fun aRepeatHasAtMostAThousandEntries() = runBlocking<Unit> {
        val body = SmallForm.input("n") + SmallForm.repeat("hh", SmallForm.input("hh/name"), "jr:count=\"/data/n\"")
        val xml = SmallForm.xml("<n>1200</n><hh><name/></hh>", body, SmallForm.bind("n", "type=\"int\""))
        SmallForm.load(xml).open().use { session ->
            assertEquals(1_000, (session.find("/data/hh") as RepeatNode).entries.size)
        }
    }

    @Test
    fun aRecordWithTooManyEntriesIsRefusedAndNotCutShort() = runBlocking<Unit> {
        val form = SmallForm.load(SmallForm.xml("<hh><name/></hh>", SmallForm.repeat("hh", SmallForm.input("hh/name"))))

        fun options(entries: Int) = SessionOptions(
            mode = SessionMode.VIEW,
            record = SavedRecord("<data id=\"test\">${"<hh><name>a</name></hh>".repeat(entries)}</data>")
        )
        val refused = refusal { form.open(options(Entries.MOST_IN_ALL + 1)) }
        assertEquals(FormErrorCode.REPEAT_FULL, refused.code)
        assertEquals(mapOf("field" to "hh", "most" to "10000"), refused.details)
        form.open(options(1_500)).use { assertEquals(1_500, (it.find("/data/hh") as RepeatNode).entries.size) }
    }

    @Test
    fun aPatternThatCouldTakeForEverIsRefusedByName() = runBlocking<Unit> {
        val xml = SmallForm.xml(
            "<name/>",
            SmallForm.input("name"),
            SmallForm.bind("name", """type="string" constraint="regex(., '(a)\1+')"""")
        )
        val refused = refusal { SmallForm.load(xml) }
        assertEquals(FormErrorCode.FORM_PATTERN_UNSAFE, refused.code)
        assertEquals("name", refused.details["field"])
        assertEquals("""(a)\1+""", refused.details["pattern"])
    }

    @Test
    fun aPatternThatIsNoneIsRefusedWithItsQuestion() = runBlocking<Unit> {
        val body = "<group ref=\"/data/hh\"><label>Household</label>${SmallForm.input("hh/phone")}</group>"
        for (rule in listOf("constraint", "relevant", "calculate")) {
            val bind = SmallForm.bind("hh/phone", """type="string" $rule="regex('x', '[0-9{11}')"""")
            val refused = refusal { SmallForm.load(SmallForm.xml("<hh><phone/></hh>", body, bind)) }
            assertEquals(FormErrorCode.FORM_PATTERN, refused.code)
            assertEquals("hh/phone", refused.details["field"])
            assertEquals("[0-9{11}", refused.details["pattern"])
        }
    }

    @Test
    fun aPatternFromAnAnswerCanNeitherStopNorBreakTheForm() = runBlocking<Unit> {
        val xml = SmallForm.xml(
            "<pattern/><text/>",
            SmallForm.input("pattern") + SmallForm.input("text"),
            SmallForm.bind("text", "type=\"string\" constraint=\"regex(., /data/pattern)\"")
        )
        SmallForm.load(xml).open().use { session ->
            session.answer("pattern", Answer.Text("(a+)+b"))
            session.answer("text", Answer.Text("a".repeat(2_000)))
            assertEquals(1, session.problems().size)
            session.answer("pattern", Answer.Text("(?<=a)b"))
            // It cannot be worked out, so it keeps nobody from finishing, and the form's owner hears of it.
            val error = session.finished().errors.single()
            assertEquals("/data/text", error.path)
            assertTrue(error.reason, "regex()" in error.reason)
            assertEquals(listOf(error), session.ruleErrors())
            session.answer("pattern", Answer.Text("a+"))
            assertEquals(emptyList<CalculationError>(), session.ruleErrors())
        }
    }

    @Test
    fun aRuleForSomethingThatDoesNotApplyIsNoMistake() = runBlocking<Unit> {
        val applies = "relevant=\"/data/child = 'yes'\""
        val xml = SmallForm.xml(
            "<child/><year/><born/>",
            listOf("child", "year", "born").joinToString("") { SmallForm.input(it) },
            SmallForm.bind("year", applies) +
                SmallForm.bind("born", "type=\"date\" $applies calculate=\"date(concat(/data/year, '-01-01'))\"")
        )
        SmallForm.load(xml).open().use { session ->
            session.answer("child", Answer.Text("no"))
            assertEquals(emptyList<CalculationError>(), session.ruleErrors())
            assertEquals(emptyList<CalculationError>(), session.finished().errors)
            session.answer("child", Answer.Text("yes"))
            session.answer("year", Answer.Text("long ago"))
            assertEquals(listOf("/data/born"), session.ruleErrors().map { it.path })
            session.answer("child", Answer.Text("no"))
            assertEquals(emptyList<CalculationError>(), session.ruleErrors())
            session.answer("child", Answer.Text("yes"))
            assertEquals(listOf("/data/born"), session.finished().errors.map { it.path })
            session.answer("year", Answer.Text("2019"))
            assertEquals(emptyList<CalculationError>(), session.ruleErrors())
        }
    }

    @Test
    fun aListThatCouldNotBeFilteredIsAMistakeUntilItCan() = runBlocking<Unit> {
        val xml = SmallForm.xml(
            "<pattern/><who/>",
            SmallForm.input("pattern") + "<select1 ref=\"/data/who\"><label>who</label>" +
                "<itemset nodeset=\"instance('all')/root/item[regex(name, /data/pattern)]\">" +
                "<value ref=\"name\"/><label ref=\"name\"/></itemset></select1>",
            model = "<instance id=\"all\"><root><item><name>a</name></item><item><name>b</name></item></root>" +
                "</instance>"
        )
        SmallForm.load(xml).open().use { session ->
            session.answer("pattern", Answer.Text("(a"))
            assertEquals(0, session.question("who").choices.size)
            assertEquals(listOf("/data/who"), session.ruleErrors().map { it.path })
            session.answer("pattern", Answer.Text("a"))
            assertEquals(1, session.question("who").choices.size)
            assertEquals(emptyList<CalculationError>(), session.ruleErrors())
        }
    }

    @Test
    fun aRuleThatFailedInAnEntryIsForgottenWithTheEntry() = runBlocking<Unit> {
        val xml = SmallForm.xml(
            "<p><pattern/><text/></p>",
            SmallForm.repeat("p", SmallForm.input("p/pattern")),
            SmallForm.bind("p/text", "type=\"string\" calculate=\"regex('x', ../pattern)\"")
        )
        SmallForm.load(xml).open().use { session ->
            val repeat = session.find("/data/p") as RepeatNode
            session.addEntry(repeat.id)
            session.answer("/data/p[2]/pattern", Answer.Text("(x"))
            assertEquals(listOf("/data/p[2]/text"), session.ruleErrors().map { it.path })
            session.removeEntry((session.find("/data/p") as RepeatNode).entries[1].id)
            assertEquals(emptyList<CalculationError>(), session.ruleErrors())
        }
    }

    /** Such a list shows no choices. That is no reason to refuse the whole form. */
    @Test
    fun aListOfEntriesWhoseValueIsNoFieldDoesNotStopTheForm() = runBlocking<Unit> {
        for (value in listOf("/data/p/name", "x y", "text()", "position(..)", "current()/name", "../p/name", "")) {
            val form = SmallForm.load(
                SmallForm.xml(
                    "<p><name/></p><who/>",
                    SmallForm.repeat("p", SmallForm.input("p/name")) + "<select1 ref=\"/data/who\"><label>who</label>" +
                        "<itemset nodeset=\"/data/p\"><value ref=\"$value\"/><label ref=\"name\"/></itemset></select1>"
                )
            )
            form.open().use { session ->
                session.answer("/data/p[1]/name", Answer.Text("Asha"))
                assertEquals(value, "Asha", session.question("/data/p[1]/name").written)
            }
        }
    }

    @Test
    fun rulesNestedWithoutEndAreRefused() = runBlocking<Unit> {
        for (rule in listOf(
            "(".repeat(20_000) + "1" + ")".repeat(20_000),
            "not(".repeat(9_000) + "1" + ")".repeat(9_000)
        )) {
            val binds = SmallForm.bind("name", "type=\"string\" relevant=\"$rule\"")
            val code = refusal { SmallForm.load(SmallForm.xml("<name/>", SmallForm.input("name"), binds)) }.code
            assertTrue("$code", code == FormErrorCode.FORM_UNUSABLE || code == FormErrorCode.FORM_EXPRESSION)
        }
    }

    @Test
    fun aFormAsksForItsFilesByNameOnly() = runBlocking<Unit> {
        val asked = ArrayList<String>()
        val files = FormFiles { name -> null.also { asked.add(name) } }
        for (address in listOf("jr://file-csv/../../databases/main.csv", "/etc/hosts", "file:///etc/hosts")) {
            val lists = "<instance id=\"l\" src=\"$address\"/>"
            val refused = refusal { SmallForm.load(SmallForm.xml("<n/>", SmallForm.input("n"), model = lists), files) }
            assertEquals(FormErrorCode.FORM_FILE_MISSING, refused.code)
        }
        assertEquals(listOf("../../databases/main.csv", "/etc/hosts", "file:///etc/hosts"), asked)
    }

    @Test
    fun aKindOfQuestionThatThisAppDoesNotHaveIsNamed() = runBlocking<Unit> {
        val upload = "<upload ref=\"/data/n\" mediatype=\"osm/*\"><label>Map</label></upload>"
        for ((body, kind) in listOf(upload to "osm/*", "<matrix ref=\"/data/n\"/>" to "matrix")) {
            val refused = refusal { SmallForm.load(SmallForm.xml("<n/>", body)) }
            assertEquals(FormErrorCode.FORM_UNUSABLE, refused.code)
            assertTrue(refused.message, "\"$kind\" (/data/n)" in refused.message.orEmpty())
        }
    }

    @Test
    fun answersAreStoredWithoutWhatXmlCannotHold() = runBlocking<Unit> {
        SmallForm.load(SmallForm.xml("<name/>", SmallForm.input("name"))).open().use { session ->
            session.answer("name", Answer.Text("a\u0000b\uD800c &amp; <x> \u09AF\u09BC"))
            assertTrue("<name>abc &amp;amp; &lt;x&gt; \u09DF</name>" in session.finished().xml)
            session.answer("name", Answer.Text(""))
            assertNull(session.question("name").answer)
        }
    }
}
