// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.vault.RecordSummary
import kotlin.time.Duration.Companion.minutes
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** A phone that the server does not accept any more, and phones that several people use. */
class CutOffTest {
    private suspend fun Field.messages() = vault.library.all(ItemKind.MESSAGE).size

    @Test
    fun `goes on sending finished records, says so, and keeps everything else`() = atWork {
        draft()
        line = noNetwork
        val made = record(files = mapOf("video.mp4" to noise(2 shl 20)))
        direct()
        server.addMessage("m-1", "Hello")
        server.revoke()
        sync()
        assertEquals(Code.DEVICE_REVOKED to "device_revoked", state.error to state.refused)
        assertEquals(0 to 1, state.unsent to state.drafts)
        assertEquals(
            RecordSummary.State.SENT to "device_revoked",
            summary(made.id).run { state to reason }
        )
        assertEquals("device_revoked", device.people.value.single().refused)
        assertEquals(0, messages())
        assertEquals(1, vault.library.forms().size)

        // It hears nothing new, but a record that is finished now goes as well, without a detour.
        server.log.clear()
        val later = record(files = mapOf("a.jpg" to "photo".utf8()))
        pass(MINUTES)
        assertTrue(later.instance in server.packages.records)
        assertEquals(0, asked("GET /pull"))

        // The administrator changes his mind.
        server.revoke("active")
        sync()
        assertNull(state.error)
        assertEquals("", state.refused)
        pass(1000)
        assertEquals("", device.people.value.single().refused)
        assertEquals(1, messages())
    }

    @Test
    fun `goes on asking for orders, so that a wipe still reaches it`() = atWork {
        draft()
        server.revoke(refused = true)
        val made = record()
        server.log.clear()
        pass(60 * MINUTES)
        assertTrue(asked("GET /pull") > 3)
        assertEquals(1 to 1, state.unsent to state.drafts)
        server.order("c-1", """{"type":"wipe","records":"drop"}""")
        pass(7 * 60 * MINUTES)
        assertTrue(device.people.value.isEmpty())
        assertEquals(listOf("c-1 done"), server.results)
        assertFalse(made.instance in server.packages.records)
    }

    @Test
    fun `keeps its records when the server does not want them either, and tries now and then`() = atWork {
        server.revoke("account_disabled", refused = true)
        val made = record()
        server.log.clear()
        pass(60 * MINUTES)
        assertEquals("account_disabled", state.refused)
        assertEquals(1 to 0, state.unsent to state.attention)
        assertTrue(server.packages.records.isEmpty())
        assertTrue("${asked("POST /packages")} tries", asked("POST /packages") in 6..9)
        server.revoke("active")
        pass(60 * MINUTES)
        assertTrue(made.instance in server.packages.records)
    }

    @Test
    fun `keeps only sealed records of a stolen phone, and hands them in when it may`() = atWork {
        draft()
        line = noNetwork
        record()
        direct()
        server.revoke(refused = true)
        server.order("c-1", """{"type":"wipe","records":"send"}""")
        reopen(unlock = false)
        pass(20 * MINUTES)
        assertEquals("c-1 done", server.results.first())
        assertNull(row().wrapping)
        assertEquals(1 to 0, state.unsent to state.drafts)
        assertTrue(server.packages.records.isEmpty())
        // The phone was found again in a drawer.
        server.revoke()
        pass(2 * 60 * MINUTES)
        assertEquals(1, server.packages.records.size)
        assertTrue(device.people.value.isEmpty())
        assertEquals(1, phone.databases.names().size)
    }

    // ---- People on one phone ----

    @Test
    fun `each have their own store, and all their records are sent`() = atWork {
        val first = engine
        line = noNetwork
        val a = record()
        first.vault.lock()
        direct()
        join()
        val b = record()
        pass(6 * MINUTES)
        val records = server.packages.records
        assertEquals(setOf(a.instance, b.instance), records.keys)
        assertNotEquals(records[a.instance]?.device, records[b.instance]?.device)
        assertEquals(2, device.people.value.size)
        assertEquals(1, vault.records.list(RecordSummary.State.SENT).size)
        device.remove(first.vault.person)
        assertEquals(listOf(person), device.people.value.map { it.id })
    }

    @Test
    fun `leave nothing behind when the app dies while one is removed`() = withNewPhone(1.minutes) {
        server.addForm("form-1")
        var step = 0
        var isWhole = false
        while (!isWhole) {
            join()
            val who = person
            var left = ++step
            killer = { --left == 0 }
            try {
                device.remove(who)
            } catch (_: Died) {
                // As it should be.
            }
            isWhole = !isDead
            die()
            device.start()
            val people = device.people.value
            assertEquals("step $step", 1 + people.size, phone.databases.names().size)
            assertEquals("step $step", 1 + 3 * people.size, phone.keys.names().size)
            for (p in people) device.remove(p.id)
        }
        assertTrue("$step steps", step > 3)
    }

    @Test
    fun `a clock that is set back does not stop sending for days`() = atWork {
        line = { answer(500) }
        val made = record()
        sync()
        direct()
        phone.setClock(-400 * DAYS)
        pass(12 * MINUTES)
        assertTrue(made.instance in server.packages.records)
    }
}
