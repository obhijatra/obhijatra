// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.vault.BAD_PIN
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.RecordSummary.State
import io.github.obhijatra.app.sync.device.vault.assertFails
import io.github.obhijatra.app.sync.device.vault.json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** The same person joins once more, with a phone that the server still knows. */
class AgainTest {
    private fun amongTrees(test: suspend Field.() -> Unit) = atWork({
        val list = """{"project":"project-1","name":"trees","title":"Trees","properties":["tree_name","height"]}"""
        put("list", "list-1", json(list))
        val data = """{"tree_name":"Oak","height":"12"}"""
        val oak = """{"list":"list-1","uuid":"$OAK","label":"Oak","version":1,"owner":"","data":$data}"""
        put("entity", "id-of-$OAK", json(oak))
        addForm("new", """{"name":"New tree"}""", newTreeForm)
        addForm("visit", """{"name":"Visit a tree"}""", visitForm)
    }, test = test)

    /** Types a wrong PIN until no PIN opens the store any more. */
    private suspend fun Field.losePin() {
        vault.lock()
        for (n in 1..10) {
            phone.sleep(60 * MINUTES)
            assertFails(if (n < 10) Code.WRONG_PIN else Code.PIN_LOCKED) { vault.unlock(BAD_PIN) }
        }
        assertFails(Code.PIN_LOCKED) { vault.unlock(GOOD_PIN) }
    }

    private suspend fun Field.stateOf(made: Made) = summary(made.id).run { state to reason }

    @Test
    fun `sends its records with its old keys also after the same person has joined again`() = atWork {
        val first = devices.single()
        line = noNetwork
        val old = listOf(record(files = mapOf("a.jpg" to "photo".utf8())), record())
        val draft = draft()
        val before = engine
        direct()
        server.revoke()
        join(account)
        val own = record()
        pass(5 * MINUTES)
        for (made in old) assertEquals(first, senderOf(made))
        assertEquals(listOf("photo"), received(old.first()))
        assertNotEquals(first, senderOf(own))
        assertEquals(0 to 0, before.state.value.unsent to state.unsent)
        // Whoever remembers the old PIN can finish the draft; it goes the same way.
        before.finalise(draft.id)
        pass(10 * MINUTES)
        assertEquals(first, senderOf(draft))
        assertEquals(4, server.packages.stored.size)
        assertEquals(listOf(false, false), device.people.value.map { it.leftover })
    }

    @Test
    fun `deletes a store whose PIN is lost once nothing is left to send`() = atWork {
        line = noNetwork
        val made = record()
        losePin()
        quiet()
        assertEquals(true to false, device.people.value.single().run { pinLocked to leftover })
        val lost = person
        direct()
        between(at("POST", "/packages") { noNetwork })
        join(account)
        quiet()

        fun leftover() = device.people.value.filter { it.leftover }.map { it.id }
        assertEquals(listOf(lost), leftover())
        reopen(unlock = true)
        assertEquals(listOf(lost), leftover())
        assertEquals(listOf(1, 0), earlier().single().run { listOf(waiting, drafts) })
        direct()
        pass(10 * MINUTES)
        assertTrue(made.instance in server.packages.records)
        assertTrue(earlier().isEmpty())
        assertOnlyMine()
    }

    @Test
    fun `says that drafts are lost with their PIN, and keeps them until the person knows`() = atWork {
        record()
        sync()
        draft()
        line = noNetwork
        val made = record()
        losePin()
        val lost = person
        direct()
        server.packages.fail = { "busy" }
        join(account)

        val told = earlier().single()
        assertEquals(listOf(lost, "Test Collector"), told.run { listOf(id, name) })
        assertEquals(listOf(true, false, false), told.run { listOf(sameAccount, canOpen, agreed) })
        assertEquals(1 to 1, told.waiting to told.drafts)
        assertFails(Code.PIN_LOCKED) { device.openEarlier(lost, GOOD_PIN) }

        server.packages.fail = { null }
        pass(10 * MINUTES)
        assertTrue(made.instance in server.packages.records)
        reopen(unlock = true)
        assertEquals(listOf(0, 1, false), earlier().single().run { listOf(waiting, drafts, agreed) })

        device.bringOver(lost, person, withoutPin = true)
        assertEquals(listOf(0, 1, true), earlier().single().run { listOf(waiting, drafts, agreed) })
        assertOnlyMine()
        assertTrue(earlier().isEmpty())
    }

    @Test
    fun `says nothing of a lost PIN if everything that was made with it has been sent`() = atWork {
        record()
        sync()
        losePin()
        join(account)
        assertTrue(earlier().isEmpty())
        assertOnlyMine()
    }

    @Test
    fun `takes drafts, sent records and changes of lists along, and the old device ends its own work`() = amongTrees {
        val sent = record("visit", files = mapOf("a.jpg" to "one".utf8())) { visit(OAK, "13") }
        sync()
        val draft = draft("new", files = mapOf("b.jpg" to "two".utf8()))
        line = noNetwork
        server.packages.lists = { "waiting" }
        val waiting = record("new") { newTree(PALM, "Palm", "3") }
        val old = person
        direct()
        server.packages.fail = { "busy" }
        join(account)
        quiet()
        assertEquals(mapOf(old to person, person to ""), device.people.value.associate { it.id to it.newer })
        val offered = earlier().single()
        assertEquals(listOf(old, "Test Collector", "Test Organisation"), offered.run { listOf(id, name, siteName) })
        assertEquals(
            listOf(true, true, false),
            offered.run { listOf(sameAccount, canOpen, agreed) }
        )
        assertEquals(1 to 1, offered.waiting to offered.drafts)
        device.engine(old).vault.lock()
        assertFails(Code.LOCKED) { device.bringOver(old, person) }
        assertFails(Code.WRONG_PIN) { device.openEarlier(old, BAD_PIN) }
        pass(MINUTES)
        bringOver(old)

        assertEquals(setOf("draft", "waiting", "sent"), states().toSet())
        assertEquals(1 to 1, state.unsent to state.drafts)

        suspend fun rows() = vault.rows.list("list-1").find("").map { it.uuid }
        assertTrue(PALM in rows())
        val opened = vault.records.open(draft.id)
        assertTrue("Rahima" in opened.answers.xml)
        assertEquals(listOf("two"), textsOf(draft))
        // Nothing readable is left of the old store, and it is still at work.
        assertEquals("" to true, device.people.value.single { it.id == old }.run { name to leftover })
        assertTrue(earlier().isEmpty())

        server.packages.fail = { null }
        pass(10 * MINUTES)
        val (first, second) = devices
        assertEquals(first, senderOf(waiting))
        assertEquals(State.SENT to "", stateOf(waiting))
        assertEquals(0, state.unsent)
        assertOnlyMine()
        // The draft goes under the new device ID, and an edit needs no file that the server has.
        engine.finalise(draft.id)
        record("visit", corrects = sent.id)
        pass(10 * MINUTES)
        assertEquals(second, senderOf(draft))
        val edit = server.packages.manifests().last()
        assertEquals(second to sent.instance, edit["device"].asText() to edit["replaces"].asText())
        assertEquals("[]", edit["files"].toString())
        // The changes go when the server has dealt with them, as in any store.
        assertTrue(PALM in rows())
        for (made in listOf(sent, waiting)) server.review(made.instance, "received", """{"lists":"done"}""")
        sync()
        assertFalse(PALM in rows())
    }

    @Test
    fun `hears why a record was refused that the old device handed in, and can send it again`() = atWork {
        line = noNetwork
        val made = record()
        val old = person
        direct()
        server.packages.fail = { "busy" }
        join(account)
        bringOver(old)
        server.packages.fail = { null }
        server.packages.reject = { "bad_content" }
        pass(10 * MINUTES)
        assertEquals(State.ATTENTION to "bad_content", stateOf(made))
        assertEquals(1 to 1, state.unsent to state.attention)
        server.packages.reject = { null }
        engine.retry(made.id)
        pass(MINUTES)
        assertEquals(State.SENT to "", stateOf(made))
        assertEquals(devices.last(), senderOf(made))
        assertOnlyMine()
    }

    @Test
    fun `takes a refused record along, and what a wiped store could not hand in for want of a form`() = atWork {
        server.packages.reject = { "bad_content" }
        val refused = record()
        sync()
        val first = person
        join(account)
        bringOver(first)
        assertEquals(State.ATTENTION to "bad_content", stateOf(refused))
        assertOnlyMine()

        server.packages.reject = { "unknown_form" }
        line = noNetwork
        val lost = record()
        direct()
        server.order("c-1", """{"type":"wipe"}""", devices.last())
        sync()
        val second = person
        assertEquals(1 to 1, state.unsent to state.attention)
        assertTrue(state.locked)
        server.packages.reject = { null }
        join(account)
        pass(10 * MINUTES)
        assertEquals(devices.last(), senderOf(lost))
        reopen(unlock = true)
        assertFalse(second in device.people.value.map { it.id })
    }

    @Test
    fun `leaves an empty store behind without a word`() = atWork {
        join(account)
        assertTrue(earlier().isEmpty())
        assertOnlyMine()
    }
}
