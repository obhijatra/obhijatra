// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.sync.device.DeviceError.Code.EDIT_NOT_ALLOWED
import io.github.obhijatra.app.sync.device.DeviceError.Code.FORM_CLOSED
import io.github.obhijatra.app.sync.device.DeviceError.Code.FORM_NOT_READY
import io.github.obhijatra.app.sync.device.DeviceError.Code.LOCKED
import io.github.obhijatra.app.sync.device.DeviceError.Code.NOT_A_DRAFT
import io.github.obhijatra.app.sync.device.DeviceError.Code.NOT_FOUND
import io.github.obhijatra.app.sync.device.DeviceError.Code.OPEN_ELSEWHERE
import io.github.obhijatra.app.sync.device.DeviceError.Code.UPDATE_NEEDED
import io.github.obhijatra.app.sync.device.vault.RecordSummary.State
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.StandardTestDispatcher
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

private const val DAY = 24 * 3_600_000L

@OptIn(ExperimentalCoroutinesApi::class)
class RecordsTest {
    private suspend fun Vault.one(id: String) = records.open(id).summary

    private suspend fun Vault.titles(vararg states: State) = records.list(*states).map { it.title }

    /** The office tells how it stands with a record. */
    private suspend fun Vault.review(
        instance: String,
        state: String,
        more: String = "",
        id: String = "item-$instance"
    ) {
        val data =
            """{"instance":"$instance","form":"form-1","state":"$state","note":"","revision":1,"may_edit":false}"""
        val changed = json(data).with("{$more}").toString()
        pull(Pulled(objects = listOf(Triple("submission", id, changed))))
    }

    // ---- Drafts ----

    @Test
    fun `drafts are saved, listed newest first, opened again and discarded`() = onPhone {
        vault.addForm()
        val a = vault.newDraft()
        phone.sleep(1000)
        val b = vault.newDraft(title = "Karim")
        phone.sleep(1000)
        vault.records.save(a, Answers("<data>later</data>", "Rahima again", place = "page 3"))
        vault.addFile(a, "a.jpg", madeUp(1))

        val again = reopen()
        assertEquals(listOf("Rahima again", "Karim"), again.titles(State.DRAFT))
        val opened = again.records.open(a)
        assertEquals(Answers("<data>later</data>", "Rahima again", "page 3"), opened.answers)
        val summary = opened.summary
        assertEquals(listOf(State.DRAFT, "form-1", ""), listOf(summary.state, summary.form, summary.replaces))
        assertEquals(listOf(summary.createdAt + 2000, 0L), listOf(summary.updatedAt, summary.finalAt))
        assertFalse(summary.mayCorrect)

        repeat(2) { again.records.discard(a) }
        assertEquals(listOf(b), again.records.list(State.DRAFT).map { it.id })
        assertEquals(emptyList<StoredFile>(), again.files.list(a))
        assertFails(NOT_FOUND) { again.records.open(a) }
        assertFails(NOT_FOUND) { again.records.save(a, Answers("", "")) }
    }

    @Test
    fun `a draft needs a form that is open and a version that is here`() = onPhone {
        assertFails(FORM_CLOSED) { vault.newDraft() }
        vault.addForm(data = formData("""{"state":"closing"}"""))
        assertFails(FORM_CLOSED) { vault.newDraft() }
        vault.addForm()
        assertFails(FORM_NOT_READY) { vault.newDraft(version = "unknown") }
        assertEquals(emptyList<String>(), vault.titles(State.DRAFT))
    }

    @Test
    fun `an app that is too old for the administrator begins no new records`() = onPhone {
        vault.addForm()
        val old = vault.newDraft()
        vault.putObject("site", "site-1", json("""{"policy":{"min_app":"0.1.1"}}"""))
        assertTrue(vault.records.appTooOld())
        assertFails(UPDATE_NEEDED) { vault.newDraft() }
        // What was begun can be finished.
        vault.records.save(old, Answers("<data/>", "done"))
        vault.finish(old)
        vault.putObject("site", "site-1", json("""{"policy":{"min_app":"0.1"}}"""))
        assertFalse(vault.records.appTooOld())
        val compared = listOf("0.10.2" to "0.9", "1" to "1.0.0", "1.0" to "1.0.1", "v2" to "10", "" to "0.1")
        val older = compared.map { (version, least) -> isOlder(version, least) }
        assertEquals(listOf(false, false, true, true, true), older)
    }

    @Test
    fun `one screen at a time works on a draft`() = onPhone {
        vault.addForm()
        val id = vault.newDraft()
        val first = vault.records.hold(id)
        assertFails(OPEN_ELSEWHERE) { vault.records.hold(id).close() }
        first.close()
        val second = vault.records.hold(id)
        first.close()
        assertFails(OPEN_ELSEWHERE) { vault.records.hold(id).close() }
        second.close()
        vault.records.hold(id).close()
    }

    @Test
    fun `nothing can be read or written while the store is locked`() = onPhone {
        vault.addForm()
        val id = vault.newDraft()
        vault.lockNow()
        assertFails(LOCKED) { vault.records.open(id) }
        assertFails(LOCKED) { vault.records.save(id, Answers("", "")) }
        assertFails(LOCKED) { vault.records.list(State.DRAFT) }
        assertFails(LOCKED) { vault.newDraft() }
        assertFails(LOCKED) { vault.finish(id) }
        assertFails(LOCKED) { vault.library.forms() }
        assertFails(LOCKED) { vault.addFile(id, "a.jpg", madeUp(1)) }
        assertFails(LOCKED) { vault.library.setSetting("a", "b") }
    }

    @Test
    fun `screens hear which part has changed, however slow they are`() = onPhone {
        vault.addForm()
        val id = vault.newDraft()
        assertEquals(setOf(Topic.RECORDS), listen { vault.newDraft() })
        assertEquals(
            setOf(Topic.RECORDS, Topic.SETTINGS, Topic.OUTBOX, Topic.ROWS),
            listen {
                vault.finish(id)
                vault.library.setSetting("a", "b")
            }
        )
        assertEquals(setOf(Topic.LOCK), listen { vault.lock() })
    }

    /** What somebody hears who looks again only after all of [work]. */
    private suspend fun Place.listen(work: suspend () -> Unit): Set<Topic> {
        val heard = mutableListOf<Set<Topic>>()
        val slow = StandardTestDispatcher(test.testScheduler)
        val listening = test.launch(slow) { vault.news.collect { heard += it } }
        test.testScheduler.runCurrent()
        work()
        test.testScheduler.runCurrent()
        listening.cancelAndJoin()
        return heard.single()
    }

    // ---- Finished records ----

    @Test
    fun `a finished record waits, is sent, and its copy goes when its time has come`() = onPhone {
        vault.addForm()
        val id = vault.newDraft()
        vault.addFile(id, "a.jpg", madeUp(PIECE))
        vault.addFile(id, "left out.jpg", madeUp(10))
        val p = vault.finish(id, but = setOf("left out.jpg"))
        assertEquals(listOf("a.jpg"), vault.files.list(id).map { it.name })
        val waiting = vault.one(id)
        assertEquals(State.WAITING, waiting.state)
        assertEquals(listOf(phone.now(), 0L), listOf(waiting.finalAt, waiting.sent))
        assertEquals(p.parts.sumOf { it.size }, waiting.size)
        assertFails(NOT_A_DRAFT) { vault.records.save(id, Answers("", "")) }
        assertFails(NOT_A_DRAFT) { vault.records.discard(id) }
        assertFails(NOT_A_DRAFT) { vault.finish(id) }

        vault.received(p, "rejected", "unknown_form")
        assertEquals("unknown_form", vault.records.list(State.ATTENTION).single().reason)
        assertEquals(0, vault.records.list(State.WAITING).size)
        vault.received(p, "quarantined", "unknown_form")
        assertEquals(State.SENT, vault.one(id).state)
        assertEquals("unknown_form", vault.one(id).reason)
        assertEquals("<data><name>Rahima</name></data>", vault.records.open(id).answers.xml)

        phone.sleep(30 * DAY - 1)
        vault.records.purge()
        assertEquals(1, vault.records.list(State.SENT).size)
        // The store need not be open for it.
        vault.lock()
        phone.sleep(1)
        vault.records.purge()
        vault.unlock(GOOD_PIN)
        assertEquals(0, vault.records.list(*State.entries.toTypedArray()).size)
        for (table in listOf(Tables.records, Tables.bodies, Tables.outbox)) {
            assertEquals(table.name, 0, vault.db.read { table.count(it) })
        }
        assertEquals(emptyList<String>(), vault.db.read { Tables.sealed.files(it) })
        // The one file that is left describes the form.
        val left = vault.db.read { Tables.files.all(it) }
        assertEquals(listOf("library"), left.map { it.owner })
        assertEquals(left.map { it.id }, vault.db.read { Tables.chunks.files(it) })
    }

    @Test
    fun `the packages of one phone make a chain`() = onPhone {
        vault.addForm()
        val all = (1..3).map { vault.finish(vault.newDraft()) }
        assertEquals(listOf(1L, 2L, 3L), all.map { it.seq })
        assertEquals(ChainState(3, all[2].hash), vault.outbox.chain())
        reopen()
        assertEquals(4, vault.finish(vault.newDraft()).seq)
    }

    // ---- Corrections ----

    @Test
    fun `who may correct a record is said by the form, by the office, and by the rights of the person`() = onPhone {
        vault.addForm("open", formData(MAY_EDIT).with("""{"version_id":"open-v1"}"""))
        vault.addForm("closed", formData("""{"version_id":"closed-v1"}"""))

        suspend fun Vault.may(id: String) = one(id).mayCorrect

        val free = vault.newDraft("open", "open-v1")
        val fixed = vault.newDraft("closed", "closed-v1")
        val packages = listOf(free, fixed).map { vault.finish(it) }
        assertEquals(listOf(true, false), listOf(vault.may(free), vault.may(fixed)))
        packages.forEach { vault.received(it) }
        assertEquals(listOf(true, false), listOf(vault.may(free), vault.may(fixed)))
        assertFails(EDIT_NOT_ALLOWED) { vault.newDraft("closed", "closed-v1", corrects = fixed) }

        // The office looks at both: it changed one itself, and sends the other one back.
        vault.review(packages[0].instance, "approved", """"revision":2""")
        vault.review(packages[1].instance, "has_issues", """"may_edit":true,"note":"The age is missing"""")
        assertEquals("approved" to false, vault.one(free).run { review to mayCorrect })
        val back = vault.one(fixed)
        assertEquals(listOf("has_issues", "The age is missing", ""), listOf(back.review, back.note, back.correctedBy))
        assertTrue(back.mayCorrect)
        vault.putObject("project", "project-1", json("""{"name":"P","capabilities":["submission.edit"]}"""))
        // Not one that somebody else has changed: nobody should correct what they cannot see.
        assertFalse(vault.may(free))
        vault.review(packages[0].instance, "approved")
        assertTrue(vault.may(free))

        // One correction at a time, and it does not count as a new record of a closed form.
        vault.addForm("closed", formData("""{"version_id":"closed-v1","state":"closing"}"""))
        val better = vault.newDraft("closed", "closed-v1", corrects = fixed)
        assertEquals(false to better, vault.one(fixed).run { mayCorrect to correctedBy })
        assertFails(EDIT_NOT_ALLOWED) { vault.newDraft("closed", "closed-v1", corrects = fixed) }
        vault.records.discard(better)
        assertTrue(vault.may(fixed))
        assertFails(NOT_FOUND) { vault.newDraft("open", "open-v1", corrects = "unknown") }
        val draft = vault.newDraft("open", "open-v1")
        assertFails(NOT_FOUND) { vault.newDraft("open", "open-v1", corrects = draft) }
    }

    @Test
    fun `a correction begins with the answers' files, and knows where they come from`() = onPhone {
        vault.addForm(data = formData(MAY_EDIT))
        val old = vault.newDraft()
        vault.addFile(old, "a.jpg", madeUp(PIECE + 1), "image/jpeg")
        val sent = vault.finish(old)
        vault.received(sent)
        val new = vault.newDraft(corrects = old)
        assertEquals(sent.instance, vault.one(new).replaces)
        vault.addFile(new, "b.jpg", madeUp(5))
        assertEquals(
            listOf("a.jpg" to sent.instance, "b.jpg" to ""),
            vault.files.list(new).map { it.name to it.from }
        )
        val copy = vault.files.list(new).first()
        assertTrue(vault.contentOf(copy.id).contentEquals(madeUp(PIECE + 1)))
        // The copy stands by itself.
        vault.files.remove(listOf(copy.id))
        assertEquals(1, vault.files.list(old).size)
    }

    @Test
    fun `it may be corrected once more when the server put the correction aside and asks again`() = onPhone {
        vault.addForm(data = formData(MAY_EDIT))
        val first = vault.newDraft()
        val sent = vault.finish(first).also { vault.received(it) }
        val second = vault.newDraft(corrects = first)
        vault.finish(second).also { vault.received(it, "quarantined", "edit_not_allowed") }
        assertEquals(State.SENT to "edit_not_allowed", vault.one(second).run { state to reason })
        vault.review(sent.instance, "received", id = "item-1")
        assertFalse(vault.one(first).mayCorrect)
        vault.review(sent.instance, "has_issues", """"may_edit":true,"note":"Please look again"""", "item-1")
        assertEquals(true to second, vault.one(first).run { mayCorrect to correctedBy })
        phone.sleep(1000)
        val third = vault.newDraft(corrects = first)
        assertEquals(false to third, vault.one(first).run { mayCorrect to correctedBy })
        vault.finish(third).also { vault.received(it) }
        assertFalse(vault.one(first).mayCorrect)
    }

    @Test
    fun `a record that the office sent back stays until it is corrected`() = onPhone {
        vault.addForm(data = formData(MAY_EDIT.replace("30", "1")))
        val (back, fine) = List(2) { vault.finish(vault.newDraft()).also { p -> vault.received(p) } }
        vault.review(back.instance, "has_issues", """"may_edit":true""")
        vault.review(fine.instance, "approved")
        phone.sleep(3 * DAY)
        reopen()
        vault.pull()
        assertEquals(listOf(back.record), vault.records.list(State.SENT).map { it.id })
        val better = vault.finish(vault.newDraft(corrects = back.record)).also { vault.received(it) }
        // The correction is what counts now.
        val item = """{"instance":"${better.instance}","form":"form-1","state":"received","note":"","revision":2}"""
        vault.pull(Pulled(objects = listOf(Triple("submission", "item-${back.instance}", item))))
        phone.sleep(3 * DAY)
        vault.pull()
        assertEquals(0, vault.records.list(State.SENT).size)
    }

    @Test
    fun `the phone says when the server lost a record, or has a newer one from another phone`() = onPhone {
        vault.addForm(data = formData(MAY_EDIT))
        val (a, b, c) = List(3) { vault.finish(vault.newDraft()).also { p -> vault.received(p) } }
        val items = listOf(a, b).map {
            val item = """{"instance":"${it.instance}","form":"form-1","state":"received","note":"","revision":1}"""
            Triple("submission", "item-${it.seq}", item)
        }
        vault.pull(Pulled(objects = items), whole = true)
        assertEquals(listOf(false, false, true), listOf(a, b, c).map { vault.one(it.record).gone })
        assertFalse(vault.one(c.record).mayCorrect)
        // Another phone of the same person has corrected the first one.
        val newer = items[0].copy(third = items[0].third.replace(a.instance, "uuid:made-elsewhere"))
        vault.pull(Pulled(objects = listOf(newer), gone = listOf("submission" to "item-2")))
        assertEquals(true to false, vault.one(a.record).run { elsewhere to mayCorrect })
        assertEquals(false to true, vault.one(b.record).run { elsewhere to gone })
    }
}
