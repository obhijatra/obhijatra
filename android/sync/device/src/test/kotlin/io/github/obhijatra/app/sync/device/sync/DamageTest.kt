// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.core.crypto.uuid
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.phone.TestIdentity
import io.github.obhijatra.app.sync.device.vault.KeyQuestion
import io.github.obhijatra.app.sync.device.vault.RecordSummary.State
import io.github.obhijatra.app.sync.device.vault.assertFails
import io.github.obhijatra.app.sync.device.vault.json
import io.github.obhijatra.app.sync.device.vault.spoil
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** The disk can spoil a single thing. That may cost this one, and never what lies next to it. */
class DamageTest {
    /** Everything that a server has to tell: two forms, one of which changes a list. */
    private fun MadeUpServer.fill() {
        addForm("form-1", """{"attachments":[{"name":"trees.csv","list":"list-1"}]}""", newTreeForm)
        addForm("form-2")
        put("project", "project-1", json("""{"name":"Health","capabilities":[]}"""))
        put("account", "account-1", json("""{"name":"Test Collector"}"""))
        put("message", "message-1", json("""{"subject":"Test","body":"Test","from":"Office","sent_at":$now}"""))
        for ((id, name) in listOf("list-1" to "trees", "list-2" to "houses")) {
            val properties = """["tree_name","height"]"""
            put("list", id, json("""{"project":"project-1","name":"$name","title":"$name","properties":$properties}"""))
            val row = if (id == "list-1") OAK else PALM
            val data = """{"tree_name":"First","height":"12"}"""
            put("entity", row, json("""{"list":"$id","uuid":"$row","label":"First","version":1,"data":$data}"""))
        }
    }

    private suspend fun Field.ready() = vault.library.forms().map { it.id to it.ready }

    private suspend fun Field.csv(list: String) =
        vault.rows.csv(list, emptyList()).use { it.readBytes() }.decodeToString()

    private suspend fun Field.plant(name: String) = record("form-1") { newTree(uuid(), name, "3") }

    // ---- From the server ----

    private val everyForm = listOf("form-1" to "form-1-v1", "form-2" to "form-2-v1")

    @Test
    fun `one thing from the server stops nothing, and comes again with the news`() {
        val kinds = with(ItemKind.Companion) { listOf(SITE, ACCOUNT, PROJECT, FORM, LIST, SUBMISSION, MESSAGE) }
        for (kind in kinds) {
            atWork({ fill() }) {
                record("form-2")
                repeat(2) { sync() }
                val whole = vault.library.all(kind).size
                val which = mapOf("form" to " AND id = 'form-1'", "list" to " AND id = 'list-1'")[kind.name].orEmpty()
                vault.spoil("objects", "kind = '${kind.name}'$which")
                assertEquals(kind.name, whole - 1, vault.library.all(kind).size)
                assertEquals(listOf("sent"), states())
                val next = record("form-2", files = mapOf("a.jpg" to "photo".utf8()))
                repeat(2) { sync() }
                assertTrue(next.instance in server.packages.records)
                assertEquals(0 to null, state.unsent to state.error)
                assertEquals(kind.name, if (kind == ItemKind.SUBMISSION) 2 else whole, vault.library.all(kind).size)
                assertEquals(everyForm, ready())
                assertEquals(listOf(State.SENT to false, State.SENT to false), records().map { it.state to it.gone })
            }
        }
    }

    @Test
    fun `a version of a form leaves the other forms, and comes again`() = atWork({ fill() }) {
        val sha256 = checkNotNull(vault.library.version("form-1-v1")).xform.sha256
        vault.spoil("versions", "id = 'form-1-v1'")
        // Nobody knows which files it needs, so they stay.
        vault.library.tidy()
        assertEquals(listOf("form-1" to null, "form-2" to "form-2-v1"), ready())
        vault.library.tidy()
        assertTrue(checkNotNull(vault.files.row(vault.files.idFor(sha256))).complete)
        sync()
        assertEquals(everyForm, ready())
        assertEquals(null to 0, state.error to state.formFilesMissing)
    }

    @Test
    fun `an earlier version keeps the files of all, and the other drafts`() = atWork({ fill() }) {
        val (lost, other) = List(2) { draft("form-2") }.also { draft("form-1") { newTree(PALM, "Palm", "3") } }
        server.addForm("form-2", """{"version_id":"form-2-v2"}""", "<h:html>newer</h:html>")
        sync()
        vault.spoil("versions", "id = 'form-2-v1'")
        vault.library.tidy()
        assertFails(Code.DAMAGED) { vault.library.xform("form-2-v1") }
        assertEquals(newTreeForm, vault.library.xform("form-1-v1"))
        assertEquals("<h:html>newer</h:html>", vault.library.xform("form-2-v2"))
        assertEquals(setOf(lost.id, other.id), records().filter { it.version == "form-2-v1" }.map { it.id }.toSet())
    }

    @Test
    fun `a part of a list closes only this list until it has come again`() {
        for (table in listOf("block_indexes", "block_bodies")) {
            atWork({ fill() }) {
                vault.spoil(table, "list = 'list-1'")
                assertFails(Code.DAMAGED) { csv("list-1") }
                assertTrue("First" in csv("list-2"))
                // A record that adds a row to it can be finished: the server makes the row.
                val made = plant("Palm")
                repeat(2) { sync() }
                assertTrue(made.instance in server.packages.records)
                assertTrue("First" in csv("list-1"))
                assertEquals(null, state.error)
            }
        }
    }

    // ---- From this phone ----

    private suspend fun Field.labels() = vault.rows.list("list-1").find("").map { it.label }

    @Test
    fun `a change of a list that was made here is left out, and the list stays open`() = atWork({ fill() }) {
        line = noNetwork
        plant("Palm")
        assertEquals(listOf("First", "Palm 3 m"), labels())
        vault.spoil("changes")
        assertEquals(listOf("First"), labels())
        plant("Pine")
        assertEquals(listOf("First", "Pine 3 m"), labels())
    }

    @Test
    fun `changes that lay on a damaged one are not shown without it`() = atWork({
        fill()
        addForm("visit", """{"attachments":[{"name":"trees.csv","list":"list-1"}]}""", visitForm)
    }) {
        line = noNetwork
        val first = vault.rows.row("list-1", OAK)
        repeat(2) { n ->
            val shown = checkNotNull(vault.rows.row("list-1", OAK))
            val branch = csv("list-1").lines()[1].split(',')[4]
            record("visit") { visit(OAK, "${20 + n}", ShownRow("${shown.version}", "${shown.trunk}", branch)) }
        }
        assertEquals("21", vault.rows.row("list-1", OAK)?.data?.get("height"))
        vault.spoil("changes", "rowid = (SELECT min(rowid) FROM changes)")
        assertEquals(first, vault.rows.row("list-1", OAK))
        assertEquals(1, vault.rows.list("list-1").size)
    }

    @Test
    fun `a setting counts as not set`() = atWork {
        vault.library.setSetting("language|form-1", "bn")
        vault.spoil("settings", "name = 'language|form-1'")
        assertEquals(null, vault.library.setting("language|form-1"))
    }

    @Test
    fun `a record is shown as damaged among the others, and can be deleted`() = atWork {
        line = noNetwork
        val lost = draft(files = mapOf("a.jpg" to "photo".utf8()))
        val other = draft()
        val finished = record()
        vault.spoil("records", "id = '${lost.id}'")
        val isDamaged = mapOf(lost.id to true, other.id to false, finished.id to false)
        assertEquals(isDamaged, records().associate { it.id to it.damaged })
        assertEquals("" to State.DRAFT, summary(lost.id).run { title to state })
        assertFails(Code.DAMAGED) { vault.records.open(lost.id) }
        assertTrue(vault.records.summary(lost.id).damaged)
        assertFails(Code.DAMAGED) { engine.finalise(lost.id) }
        engine.finalise(other.id)
        direct()
        pass(MINUTES)
        assertEquals(setOf(other.instance, finished.instance), server.packages.records.keys)
        vault.records.discard(lost.id)
        assertEquals(setOf(other.id, finished.id), records().map { it.id }.toSet())
    }

    @Test
    fun `answers that cannot be read leave the record its name`() = atWork {
        val lost = draft()
        vault.spoil("bodies", "id = '${lost.id}'")
        assertFails(Code.DAMAGED) { vault.records.open(lost.id) }
        assertEquals("Rahima" to false, vault.records.summary(lost.id).run { title to damaged })
    }

    @Test
    fun `a sent record that is damaged is still told from one that the server has lost`() = atWork {
        val made = record()
        repeat(2) { sync() }
        vault.spoil("records")
        repeat(2) { sync() }
        assertEquals(Triple(State.SENT, true, false), summary(made.id).run { Triple(state, damaged, gone) })
    }

    @Test
    fun `one refused record that does not say its form any more does not keep the others here`() = atWork {
        val who = account
        line = noNetwork
        val (lost, other) = List(2) { record() }
        val old = person
        direct()
        server.restore(forms = false)
        sync()
        join(who)
        pass(MINUTES)
        bringOver(old)
        vault.spoil("outbox", "record = '${lost.id}'", column = "about")
        server.addForm("form-9")
        repeat(2) { sync() }
        assertEquals(setOf(other.instance), server.packages.records.keys)
        assertEquals(1 to 1, state.unsent to state.attention)
    }

    // ---- Accepted keys ----

    private fun secret(ana: TestIdentity) = """{"encryption":{"mode":"e2ee","recipients":["${ana.recipient}"]}}"""

    private suspend fun Field.question() = checkNotNull(vault.library.form("form-1")).question

    @Test
    fun `accepted keys are asked for again, and nothing is sealed for the server instead`() {
        val ana = TestIdentity.make()
        atWork({ addForm("form-1", secret(ana)) }) {
            accept()
            vault.registry.db.spoil("accepted", "1", "box")
            assertEquals(KeyQuestion.FIRST, question())
            assertFails(Code.KEYS_NOT_ACCEPTED) { draft() }
            // The server says that it may read the records now.
            server.addForm("form-1")
            sync()
            assertEquals(null, state.error)
            assertEquals(KeyQuestion.OPENED, question())
            assertFails(Code.KEYS_NOT_ACCEPTED) { draft() }
            accept()
            draft()
            assertEquals(KeyQuestion.NOTHING, question())
        }
    }

    @Test
    fun `accepted keys are asked for again also after the person has joined once more`() {
        val ana = TestIdentity.make()
        atWork({ addForm("form-1", secret(ana)) }) {
            accept()
            vault.registry.db.spoil("accepted", "1", "box")
            val old = person
            // Set up again, it knows neither the phone nor the account, and says that it may open the records.
            server.restore(forms = true)
            server.addForm("form-1")
            sync()
            join()
            assertEquals(KeyQuestion.NOTHING, question())
            bringOver(old)
            assertEquals(KeyQuestion.OPENED, question())
            assertFails(Code.KEYS_NOT_ACCEPTED) { record() }
        }
    }
}
