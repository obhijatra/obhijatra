// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.RecordSummary.State
import io.github.obhijatra.app.sync.device.vault.assertFails
import kotlin.time.Duration.Companion.minutes
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

private const val MIB = 1L shl 20

/** A phone that is full, or nearly. What waits to be sent is what makes room again, so sending must go on. */
class FullPhoneTest {
    /** Nothing more fits into these tables for as long as [isFull] says so. */
    private fun Field.noRoomIn(vararg tables: String, isFull: () -> Boolean = { true }) {
        val before = phone.databases.fault
        phone.databases.fault = { sql ->
            before(sql)
            if (isFull() && tables.any { "INTO $it " in sql }) throw PhoneFault(PhoneFault.Code.STORAGE_FULL)
        }
    }

    private suspend fun Field.formIds() = vault.library.forms().map { it.id }

    // ---- Not one byte is free ----

    @Test
    fun `hands in every record with its photo, and the contents go once`() = atWork(timeout = 2.minutes) {
        line = noNetwork
        val made = List(3) { record(files = mapOf("a.jpg" to noise(300_000, seed = it))) }
        pass(MINUTES)
        direct()
        var sent = 0L
        between { next -> { r -> next(r).also { sent += r.body?.size ?: 0 } } }
        isDiskFull = { true }
        sync()
        assertEquals(made.map { it.instance }.toSet(), server.packages.records.keys)
        assertEquals(Code.STORAGE_FULL, state.error)
        val once = sent
        pass(DAYS)
        // What goes on is hearing whether there are orders, and telling the office.
        assertTrue("$once bytes at first, $sent in all", once in 900_000..1_100_000 && sent - once < 300_000)
        assertEquals("nothing of a record goes twice", 3, server.packages.stored.size)
        assertEquals(listOf(3, 0), listOf(state.unsent, state.attention))

        isDiskFull = { false }
        pass(10 * MINUTES)
        assertEquals(0, state.unsent)
        sync()
        assertNull(state.error)
        vault.unlock(GOOD_PIN)
        assertEquals(List(3) { State.SENT }, records().map { it.state })
        assertTrue("the time is that of the receipt", records().all { it.sentAt < phone.now() - DAYS + MINUTES })
    }

    @Test
    fun `sends although copies are due for deletion that cannot be deleted`() = atWork({
        addForm("form-1", """{"settings":{"auto_send":true,"keep_sent_days":1,"allow_edit_sent":false}}""")
    }) {
        record()
        sync()
        line = noNetwork
        val made = record()
        quiet()
        isDiskFull = { true }
        phone.sleep(3 * DAYS)
        direct()
        sync()
        assertTrue(made.instance in server.packages.records)
        isDiskFull = { false }
    }

    @Test
    fun `goes on checking in and sending while the app can note nothing about itself`() = atWork {
        line = noNetwork
        val first = record(files = mapOf("a.jpg" to noise(1000)))
        direct()
        var isFull = true
        noRoomIn("meta", "objects") { isFull }
        passInUse(20 * MINUTES)
        assertTrue(first.instance in server.packages.records)
        assertTrue(server.devices.values.single().checkIns.size > 1)
        isFull = false
        passInUse(20 * MINUTES)
        assertNull(state.error)
    }

    // ---- News for which there is no room ----

    @Test
    fun `news that find no room hold up neither photos nor records that are finished later`() =
        atWork(timeout = 2.minutes) {
            line = noNetwork
            val first = record(files = mapOf("a.jpg" to noise(300_000)))
            server.addForm("form-2")
            var isFull = true
            noRoomIn("objects") { isFull }
            val before = state.lastSync
            passInUse(6 * MINUTES)
            direct()
            passInUse(20 * MINUTES)
            assertTrue(first.instance in server.packages.records)
            assertEquals(listOf(0, Code.STORAGE_FULL, before), listOf(state.unsent, state.error, state.lastSync))

            passInUse(60 * MINUTES)
            val checkIns = server.devices.values.single().checkIns.size
            val second = record(files = mapOf("a.jpg" to noise(1000)))
            passInUse(MINUTES)
            assertTrue(second.instance in server.packages.records)
            assertTrue("the office hears of it", server.devices.values.single().checkIns.size > checkIns)

            isFull = false
            sync()
            assertNull(state.error)
            assertEquals(listOf("form-1", "form-2"), formIds())
        }

    @Test
    fun `they come by themselves when there is room again`() = atWork {
        server.addForm("form-2")
        var isFull = true
        noRoomIn("objects") { isFull }
        sync()
        assertEquals(Code.STORAGE_FULL, state.error)
        isFull = false
        passInUse(20 * MINUTES)
        assertNull(state.error)
        assertEquals(2, formIds().size)
    }

    @Test
    fun `they leave the room that sending needs`() = atWork {
        server.addForm("form-2")
        phone.space = 5 * MIB
        val made = record()
        sync()
        assertTrue(made.instance in server.packages.records)
        assertEquals(1, formIds().size)
        phone.space = 100 * MIB
        sync()
        assertEquals(2, formIds().size)
    }

    @Test
    fun `an order to lock is obeyed although the news with it find no room`() = atWork {
        server.addForm("form-2")
        server.order("c-1", """{"type":"lock"}""")
        noRoomIn("objects")
        sync()
        assertFalse(vault.unlocked.value)
        sync()
        assertEquals(listOf("c-1 done"), server.results)
    }

    // ---- Files ----

    @Test
    fun `a file of a form that does not fit holds up no film of a record`() = atWork(timeout = 2.minutes) {
        fast()
        line = noNetwork
        val made = record(files = mapOf("video.mp4" to noise(3 shl 20, seed = 2)))
        phone.space = 30 * MIB
        val film = server.addFile(noise(15 shl 20, seed = 9)).toString().dropLast(1)
        server.addForm("form-2", """{"attachments":[$film,"name":"film.mp4","type":"video/mp4"}]}""")
        direct()
        passInUse(20 * MINUTES)
        assertTrue(made.instance in server.packages.records)
        sync()
        assertEquals(1 to Code.STORAGE_FULL, state.formFilesMissing to state.error)
    }

    @Test
    fun `finishing may use half of the room that photos leave`() = atWork {
        val made = draft(files = mapOf("a.jpg" to noise(1000)))
        phone.space = 10 * MIB
        assertFails(Code.STORAGE_FULL) { engine.finalise(made.id) }
        phone.space = 10 * MIB + 1000
        engine.finalise(made.id)
        // Answers alone are always tried.
        val other = draft()
        phone.space = 0
        engine.finalise(other.id)
    }
}
