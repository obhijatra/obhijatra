// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import io.github.obhijatra.app.feature.work.WorkPlace.Main
import io.github.obhijatra.app.sync.device.phone.TestIdentity
import io.github.obhijatra.app.sync.device.vault.json
import io.github.obhijatra.app.sync.device.vault.newDraft
import kotlinx.coroutines.delay
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** One record from being refused to being accepted, and the keys of a form. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36])
class RecordAndKeysTest {
    @get:Rule
    val folder = TemporaryFolder()

    private fun atWork(form: String = "{}", test: suspend AtWork.() -> Unit) =
        atWork(folder, { server.addForm("form-1", form) }, test)

    private fun AtWork.look(record: String): RecordHolder =
        open<RecordHolder>(WorkPlace.Record(record)).also { watch(it.state) }

    private suspend fun RecordHolder.page(what: (RecordPage) -> Boolean = { true }): RecordPage =
        state.until { it.page.orNull()?.let(what) == true }.page.orNull()!!

    @Test
    fun `a record is refused, sent again, sent back by the office, corrected and approved`() = atWork {
        server.packages.reject = { "bad_content" }
        val first = finish("Pond", photo = 5_000)
        engine.sendNow()
        val record = look(first)
        val refused = record.page { it.record.stage == Stage.ATTENTION }
        assertEquals("bad_content" to 1, refused.record.reason to refused.files)
        assertEquals("form-1" to emptyList<FormChoice>(), refused.form to refused.choices)
        assertEquals(1, desk.frame.state.until { it.sending.attention == 1 }.sending.attention)

        server.packages.reject = { null }
        record.actions.sendAgain()
        record.actions.sendAgain()
        assertTrue(record.state.until { it.busy }.busy)
        record.page { it.record.stage == Stage.SENT }
        assertFalse(record.state.until { !it.busy }.busy)
        assertEquals(1, server.packages.stored.size)

        review(first, "has_issues", """{"may_edit":true,"note":"How deep is it?"}""")
        val asked = record.page { it.asks }
        assertEquals("How deep is it?" to true, asked.note to asked.mayCorrect)
        val home: FormsHolder = open(Main.FORMS)
        watch(home.state)
        val wanted = home.state.until { !it.page.orNull()?.corrections.isNullOrEmpty() }.page.orNull()!!.corrections
        assertEquals(CorrectionItem(first, "Pond", FormName("Household visit"), "How deep is it?"), wanted.single())

        val second = vault.newDraft(version = "form-1-v1", title = "Pond", corrects = first)
        // It is begun, so it goes on instead of being begun twice.
        assertEquals(CorrectionOf(second, finished = false), record.page { it.correction != null }.correction)
        engine.finalise(second)
        engine.sendNow()
        val corrected = record.page { it.corrected }
        assertFalse(corrected.asks)
        val correction = look(second)
        val sent = correction.page { it.record.stage == Stage.SENT }
        assertTrue(sent.isCorrection)
        assertEquals(first, sent.corrects)
        review(second, "approved")
        assertEquals(Review.APPROVED, correction.page { it.record.review == Review.APPROVED }.record.review)
        val outbox: OutboxHolder = open(Main.OUTBOX)
        watch(outbox.state)
        val all = outbox.state.here { page -> page.sent.any { it.review == Review.APPROVED } }.sent
        assertEquals(mapOf(first to true, second to false), all.associate { it.id to it.corrected })
        assertTrue(home.state.until { it.page.orNull()?.corrections?.isEmpty() == true }.page is Loaded.Here)
    }

    @Test
    fun `what goes wrong with sending again is said, and the record stays`() = atWork {
        server.packages.reject = { "bad_content" }
        val id = finish("Pond")
        engine.sendNow()
        val record = look(id)
        record.page { it.record.stage == Stage.ATTENTION }
        diskIsFull(true)
        record.actions.sendAgain()
        assertEquals("storage_full", record.state.until { it.problem != null }.problem)
        assertFalse(record.state.until { !it.busy }.busy)
        diskIsFull(false)
        server.packages.reject = { null }
        record.actions.sendAgain()
        record.page { it.record.stage == Stage.SENT }
        assertNull(record.state.value.problem)
    }

    @Test
    fun `a record whose form is in another project now goes there once the person says so`() = atWork {
        server.packages.reject = { "unknown_form" }
        val id = finish("Pond")
        server.delete("form", "form-1")
        engine.sendNow()
        server.put("project", "project-7", json("""{"name":"Health","description":"","colour":""}"""))
        server.addForm("form-7", """{"project":"project-7"}""")
        engine.sendNow()
        val record = look(id)
        val lost = record.page { it.choices.isNotEmpty() }
        assertEquals("unknown_form" to null, lost.record.reason to lost.record.form)
        assertEquals(listOf(FormChoice("form-7", "Household visit", "2026122601", "Health")), lost.choices)
        server.packages.reject = { null }
        record.actions.sendAs("form-7")
        val sent = record.page { it.record.stage == Stage.SENT }
        assertEquals("form-7" to emptyList<FormChoice>(), sent.form to record.page { it.choices.isEmpty() }.choices)
    }

    @Test
    fun `a record that is not here says so, and one that the server lost as well`() = atWork {
        val nothing = look("no-such-record")
        assertEquals(Loaded.Failed("not_found"), nothing.state.until { it.page is Loaded.Failed }.page)
        val id = finish("Pond")
        engine.sendNow()
        val record = look(id)
        review(id, "received")
        record.page { it.record.stage == Stage.SENT }
        server.delete("submission", server.packages.itemOf(vault.records.open(id).summary.instance))
        engine.sendNow()
        assertTrue(record.page { it.gone }.gone)
    }

    @Test
    fun `a record that is sent while it is open, and of which no copy is kept, was handed in`() =
        atWork(KEEPS_NOTHING) {
            val id = finish("Pond")
            val open = look(id)
            open.page()
            // The person has gone on from this one to its answers, and comes back to it later.
            val below: RecordHolder = open(WorkPlace.Record(id))
            below.page()
            sendAndClear()
            for (record in listOf(open, below)) {
                val gone = record.state.until { it.handedIn != null }
                assertEquals("Pond" to Loaded.Failed("not_found"), gone.handedIn?.title to gone.page)
            }
            // Of what was never here nothing can be said.
            assertNull(look(id).state.until { it.page is Loaded.Failed }.handedIn)
            app.session.lock()
            delay(1_000)
            assertEquals(List(2) { RecordScreenState() }, listOf(open, below).map { it.state.value })
        }

    // ---- Keys ----

    private val ana = TestIdentity.make()
    private val thief = TestIdentity.make()

    private fun sealedFor(vararg who: TestIdentity) =
        """{"encryption":{"mode":"e2ee","recipients":[${who.joinToString { "\"${it.recipient}\"" }}]}}"""

    private fun AtWork.keys(): KeysHolder = open<KeysHolder>(WorkPlace.Keys("form-1")).also { watch(it.state) }

    private suspend fun KeysHolder.page(what: (KeysPage) -> Boolean = { true }): KeysPage =
        state.until { it.page.orNull()?.let(what) == true }.page.orNull()!!

    @Test
    fun `the first keys are accepted on the way to a new record`() = atWork(sealedFor(ana)) {
        val keys = keys()
        val first = keys.page()
        assertEquals(KeyQuestion.FIRST to true, first.question to first.canAccept)
        assertEquals(emptyList<String>() to 1, first.accepted to first.asked.size)
        keys.actions.accept()
        keys.actions.accept()
        val after = keys.page { it.question == KeyQuestion.NONE }
        assertEquals(first.asked to emptyList<String>(), after.accepted to after.asked)
        assertEquals(listOf<WorkPlace>(WorkPlace.NewRecord("form-1")), host.replaced)
    }

    @Test
    fun `other keys are compared again, and never accepted unseen`() = atWork(sealedFor(ana)) {
        vault.library.acceptSealing("form-1", vault.library.form("form-1")!!.sealingChange!!)
        val home: FormsHolder = open(Main.FORMS)
        watch(home.state)
        assertNull(home.state.until { it.page is Loaded.Here }.warnings.keysChanged)
        server.addForm("form-1", sealedFor(ana, thief))
        engine.sendNow()
        assertEquals("form-1", home.state.until { it.warnings.keysChanged != null }.warnings.keysChanged)
        val keys = keys()
        val changed = keys.page { it.question == KeyQuestion.KEYS }
        assertEquals(1 to 2, changed.accepted.size to changed.asked.size)

        // While the person is comparing, the server names yet another one. The phone hears of it at the same moment
        // as the person presses.
        server.addForm("form-1", sealedFor(thief))
        engine.sendNow()
        keys.actions.accept()
        assertEquals("not_compared", keys.state.until { it.problem != null }.problem)
        assertEquals(1, keys.page { it.asked.size == 1 }.asked.size)
        assertTrue(host.replaced.isEmpty())
        keys.actions.accept()
        keys.page { it.question == KeyQuestion.NONE }
        assertNull(keys.state.value.problem)
        assertEquals(listOf<WorkPlace>(Main.FORMS), host.replaced)
    }

    @Test
    fun `a form that is opened, left without keys or withdrawn says so`() = atWork(sealedFor(ana)) {
        vault.library.acceptSealing("form-1", vault.library.form("form-1")!!.sealingChange!!)
        val keys = keys()
        assertEquals(KeyQuestion.NONE, keys.page().question)
        server.addForm("form-1")
        engine.sendNow()
        val opened = keys.page { it.question == KeyQuestion.OPENED }
        assertEquals(true to emptyList<String>(), opened.canAccept to opened.asked)
        server.addForm("form-1", sealedFor())
        engine.sendNow()
        assertFalse(keys.page { it.question == KeyQuestion.NONE_LEFT }.canAccept)
        server.delete("form", "form-1")
        engine.sendNow()
        assertEquals(Loaded.Failed("not_found"), keys.state.until { it.page is Loaded.Failed }.page)
        // There is nothing left to accept.
        keys.actions.accept()
        delay(1_000)
        assertNull(keys.state.value.problem)
    }
}
