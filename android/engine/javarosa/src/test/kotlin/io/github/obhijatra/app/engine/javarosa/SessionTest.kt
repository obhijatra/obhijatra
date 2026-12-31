// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.FormErrorCode
import io.github.obhijatra.app.engine.api.FormLayout
import io.github.obhijatra.app.engine.api.Move
import io.github.obhijatra.app.engine.api.PageKind
import io.github.obhijatra.app.engine.api.QuestionNode
import io.github.obhijatra.app.engine.api.SavedRecord
import io.github.obhijatra.app.engine.api.SessionEvent
import io.github.obhijatra.app.engine.api.SessionMode
import io.github.obhijatra.app.engine.api.SessionOptions
import io.github.obhijatra.app.engine.api.Summary
import io.github.obhijatra.app.engine.api.UserDetails
import io.github.obhijatra.app.engine.javarosa.SmallForm.bind
import io.github.obhijatra.app.engine.javarosa.SmallForm.input
import io.github.obhijatra.app.engine.javarosa.SmallForm.repeat
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** What the screens build on beyond the rules of forms, which ConformanceTest covers. */
class SessionTest {
    private val simple = SmallForm.xml(
        "<name/><age/>",
        input("name", "Name") + input("age", "Age of &lt;output value=\"/data/name\"/&gt;"),
        bind("age", "type=\"int\" relevant=\"/data/name != ''\" constraint=\". &lt; 120\"")
    )

    private fun record(inside: String) =
        SavedRecord("<data id=\"test\">$inside<meta><instanceID>uuid:1</instanceID></meta></data>")

    @Test
    fun aPathLeadsToTheQuestionNotToAGroupWithoutANameAroundIt() = runBlocking<Unit> {
        val body = "<group><label>Only words</label>${input("a")}${input("b")}</group>"
        SmallForm.load(SmallForm.xml("<a/><b/>", body)).open().use { session ->
            for (path in listOf("/data/a", "a", "/data/b")) assertTrue(path, session.find(path) is QuestionNode)
            assertNull(session.find("/data/c"))
            assertNull(session.goTo("c"))
        }
    }

    @Test
    fun whatHappensIsToldWithoutTheAnswers() = runBlocking<Unit> {
        val seen = ArrayList<SessionEvent>()
        var time = 1000L
        val session = SmallForm.load(simple).open(SessionOptions(now = { time++ }, onEvent = seen::add))
        session.answer("name", Answer.Text("Asha"))
        session.next()
        session.answer("age", Answer.Number(500.0))
        session.next()
        session.answer("age", null)
        session.finalise()
        val expected = listOf(
            SessionEvent.Opened(1000, SessionMode.NEW),
            SessionEvent.PageShown(1001, "/data/name"),
            SessionEvent.Changed(1002, "/data/name"),
            SessionEvent.PageShown(1003, "/data/age"),
            SessionEvent.Changed(1004, "/data/age"),
            SessionEvent.ProblemsFound(1005, 1),
            SessionEvent.Changed(1006, "/data/age"),
            SessionEvent.Finalised(1007)
        )
        assertEquals(expected, seen)
        session.close()
    }

    @Test
    fun theWholeFormCanStandOnOnePage() = runBlocking<Unit> {
        SmallForm.load(simple).open(SessionOptions(layout = FormLayout.SINGLE)).use { session ->
            val page = checkNotNull(session.screen().page)
            assertEquals(PageKind.FORM, page.ref.kind)
            assertEquals(listOf("name"), page.questions.map { it.field })
            assertNull(session.goTo("age"))
            assertNull((session.next() as Move.Moved).screen.page)
        }
    }

    @Test
    fun aProblemIsShownWhenThePersonLeavesTheFieldAndGoesOnceItIsPutRight() = runBlocking<Unit> {
        SmallForm.load(simple).open().use { session ->
            session.answer("name", Answer.Text("Asha"))
            session.answer("age", Answer.Number(500.0))
            assertNotNull(session.question("age").problem)
            assertNull(session.question("age").error)
            session.check(session.question("age").id)
            assertNotNull(session.question("age").error)
            session.answer("age", Answer.Number(50.0))
            assertNull(session.question("age").error)
            session.answer("age", Answer.Number(500.0))
            assertNull(session.question("age").error)
        }
    }

    @Test
    fun thereIsAnOutlineACountOfAnswersAndAShareDone() = runBlocking<Unit> {
        val xml = SmallForm.xml(
            "<who><name/><phone/></who><child><name/></child><end/>",
            "<group ref=\"/data/who\"><label>Who</label>${input("who/name")}${input("who/phone")}</group>" +
                repeat("child", input("child/name")) + input("end"),
            bind("who/phone", "type=\"string\" relevant=\"../name = 'x'\"") +
                bind("child/name", "type=\"string\" required=\"true()\"")
        )
        SmallForm.load(xml).open().use { session ->
            assertEquals(0f, session.screen().progress)
            session.answer("who/name", Answer.Text("করিমন"))
            assertEquals(1f, session.goToEnd().progress)
            assertEquals(
                listOf(
                    Triple(0, "/data/who", "/data/who/name"),
                    Triple(1, "/data/who/name", "/data/who/name"),
                    Triple(0, "/data/child", "/data/child"),
                    Triple(1, "/data/child[1]", "/data/child[1]/name"),
                    Triple(2, "/data/child[1]/name", "/data/child[1]/name"),
                    Triple(0, "/data/end", "/data/end")
                ),
                session.outline().map { Triple(it.depth, it.path, it.page.path) }
            )
            assertEquals(Summary(answered = 1, notRelevant = 1, leftBlank = 1, problems = 1), session.summary())
            assertEquals(
                listOf(1 to 1, 2 to null, 2 to 1, null to 1),
                session.pages().map { it.section to it.question }
            )
        }
    }

    @Test
    fun theHeadOfATableOfChoicesIsNoQuestion() = runBlocking<Unit> {
        fun row(name: String, look: String) =
            "<select1 ref=\"/data/t/$name\" appearance=\"$look\"><label>$name</label>" +
                "<item><label>Yes</label><value>y</value></item></select1>"
        val rows = row("head", "label") + row("a", "list-nolabel") + row("b", "list-nolabel")
        val body = "<group ref=\"/data/t\" appearance=\"field-list\"><label>Table</label>$rows</group>"
        val form = SmallForm.load(SmallForm.xml("<t><head/><a/><b/></t>", body))
        assertEquals(listOf("t/a", "t/b"), form.questions.map { it.field })
        form.open().use { session ->
            val page = checkNotNull(session.screen().page)
            assertEquals(3, page.nodes.size)
            assertEquals(listOf("t/a", "t/b"), page.questions.map { it.field })
            assertEquals(listOf("/data/t", "/data/t/a", "/data/t/b"), session.outline().map { it.path })
            assertEquals(2, session.summary().leftBlank)
        }
    }

    @Test
    fun aFinishedRecordIsShownAsItIsAndNothingChangesIt() = runBlocking<Unit> {
        val xml = SmallForm.xml(
            "<name/><doubled/><day/>",
            input("name") + input("doubled") + input("day"),
            bind("doubled", "type=\"string\" readonly=\"true()\" calculate=\"concat(/data/name, /data/name)\"") +
                bind("day", "type=\"date\" jr:preload=\"date\" jr:preloadParams=\"today\"")
        )
        val given = record("<name>A</name><doubled>as it was</doubled><day>2020-01-01</day>")
        SmallForm.load(xml).open(SessionOptions(mode = SessionMode.VIEW, record = given)).use { session ->
            val refused = refusal { session.answer("name", Answer.Text("B")) }
            assertEquals(FormErrorCode.QUESTION_READONLY, refused.code)
            assertTrue(session.question("name").isReadOnly)
            val sent = session.save().xml
            for (part in listOf("<name>A<", "<doubled>as it was<", "<day>2020-01-01<", "<instanceID>uuid:1<")) {
                assertTrue(sent, part in sent)
            }
        }
    }

    @Test
    fun aFormCanBeOpenManyTimesAtOnce() = runBlocking<Unit> {
        val form = SmallForm.load(simple)
        val first = form.open()
        first.answer("name", Answer.Text("first"))
        val ids = (1..12).map { i ->
            form.open().use { session ->
                assertNull(session.question("name").answer)
                session.answer("name", Answer.Text("n$i"))
                session.finished().also { assertTrue("<name>n$i</name>" in it.xml) }.instanceId
            }
        }
        assertEquals(12, ids.toSet().size)
        assertEquals("first", first.question("name").written)
        first.close()
    }

    @Test
    fun aNewRecordStartsFromTheOneThatWasLastSaved() = runBlocking<Unit> {
        val xml = SmallForm.xml(
            "<village/>",
            input("village"),
            bind("village", "type=\"string\"") +
                "<setvalue event=\"odk-instance-first-load\" ref=\"/data/village\" " +
                "value=\"instance('__last-saved')/data/village\"/>",
            "<instance id=\"__last-saved\" src=\"jr://instance/last-saved\"/>"
        )
        val form = SmallForm.load(xml)
        assertTrue(form.usesLastSaved)

        suspend fun village() = form.open().use { it.question("village").written }
        assertNull(village())
        form.setLastSaved("<data id=\"test\"><village>North</village></data>")
        assertEquals("North", village())
        form.setLastSaved(null)
        assertNull(village())
    }

    @Test
    fun aRecordThatCannotBeOneOfThisFormIsRefused() = runBlocking<Unit> {
        val form = SmallForm.load(simple)
        val cases = mapOf(
            "<data id=\"other\"/>" to FormErrorCode.RECORD_WRONG_FORM,
            "<data id=\"test\">" to FormErrorCode.RECORD_NOT_XML,
            "<!DOCTYPE data><data id=\"test\"/>" to FormErrorCode.FORM_HAS_DOCTYPE
        )
        for ((xml, code) in cases) {
            val options = SessionOptions(mode = SessionMode.EDIT, record = SavedRecord(xml))
            assertEquals(code, refusal { form.open(options) }.code)
        }
        form.open().close()
    }

    @Test
    fun aCorrectionPointsToTheRecordItTakesThePlaceOf() = runBlocking<Unit> {
        val options = SessionOptions(mode = SessionMode.EDIT, record = record("<name>A</name><age>4</age>"))
        val form = SmallForm.load(simple)
        val draft = form.open(options).use { session ->
            session.answer("name", Answer.Text("B"))
            session.save()
        }
        form.open(SessionOptions(mode = SessionMode.EDIT, draft = draft)).use { session ->
            val sent = session.finished()
            assertNotNull(sent.instanceId.takeIf { it != "uuid:1" && "<instanceID>$it</instanceID>" in sent.xml })
            assertTrue(sent.xml, "<deprecatedID>uuid:1</deprecatedID>" in sent.xml)
            assertTrue(sent.xml, "<name>B</name><age>4</age>" in sent.xml)
        }
    }

    @Test
    fun whatTheAppDoesNotHandInStaysEmpty() = runBlocking<Unit> {
        val names = listOf("deviceid", "simserial", "subscriberid", "phonenumber", "email", "username")
        val binds = names.joinToString("") {
            bind(it, "type=\"string\" jr:preload=\"property\" jr:preloadParams=\"$it\"")
        }
        val form = SmallForm.load(SmallForm.xml(names.joinToString("") { "<$it/>" }, "", binds))
        val user = UserDetails(email = "a@example.org", phone = "01700000000")
        form.open(SessionOptions(device = "phone:1", user = user)).use { session ->
            val xml = session.finished().xml
            for (name in listOf("simserial", "subscriberid", "username")) assertTrue(xml, "<$name></$name>" in xml)
            assertTrue(xml, "<deviceid>phone:1</deviceid>" in xml)
            assertTrue(xml, "<phonenumber>01700000000</phonenumber><email>a@example.org</email>" in xml)
        }
    }

    @Test
    fun answersAreNotInWhatALogWouldShow() = runBlocking<Unit> {
        val options = SessionOptions(user = UserDetails("Asha"), prefill = mapOf("name" to "Asha"))
        SmallForm.load(simple).open(options).use { session ->
            assertEquals("Asha", session.question("name").written)
            for (shown in listOf(options, options.user, session.save(), session.finished())) {
                assertFalse("$shown", "Asha" in shown.toString())
            }
        }
    }
}
