// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.core.crypto.text
import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.phone.NetworkFacts
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.Pins
import io.github.obhijatra.app.sync.device.vault.assertFails
import kotlin.time.Duration.Companion.minutes
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** An order to wipe the phone: what goes, what is still handed in, and when the last trace is gone. */
class WipeTest {
    private val hour = 60 * MINUTES

    /** Nothing of the person is on the phone any more, not even a key. */
    private fun Field.assertGone(message: String = "") {
        assertTrue(message, device.people.value.isEmpty())
        assertEquals(message, 1, phone.databases.names().size)
        // The one that is left protects the names of people, and there are none.
        assertEquals(message, 1, phone.keys.names().size)
    }

    private fun Field.wipe(id: String = "c-1", records: String = "send") =
        server.order(id, """{"type":"wipe","records":"$records"}""")

    @Test
    fun `makes everything unreadable, keeps unsent records sealed, sends them, and then goes`() = atWork {
        draft(files = mapOf("a.jpg" to "a".utf8()))
        record()
        sync()
        line = noNetwork
        val unsent = record(files = mapOf("b.jpg" to "the last photo".utf8()))
        direct()
        wipe()
        // Contents go before news, but the file does not get through while the order is carried out.
        between(at("PATCH", "/packages") { noNetwork })
        sync()
        quiet()
        assertFalse(vault.unlocked.value)
        val left = device.people.value.single()
        assertEquals("" to true, left.name to left.leftover)
        val empty = listOf("objects", "versions", "files", "chunks", "records", "bodies", "blocks", "changes")
        assertEquals(empty.map { 0L }, counts(*empty.toTypedArray()))
        assertEquals(listOf(1L), counts("outbox"))
        assertNull(row().wrapping)
        assertNull(row().recordKey)
        assertEquals(0, row().names.size)
        assertFails(Code.NOT_FOUND) { vault.unlock(GOOD_PIN) }
        assertFails(Code.UNSENT_RECORDS) { device.remove(person) }

        direct()
        pass(12 * MINUTES)
        val file = server.packages.records[unsent.instance]?.files?.single()
        assertEquals("the last photo", file?.let { text(it.bytes) })
        assertEquals(listOf("c-1 done"), server.results)
        assertGone()
    }

    @Test
    fun `is done although the store is locked`() = atWork {
        draft()
        reopen(unlock = false)
        pass(MINUTES)
        wipe()
        pass(hour)
        device.shown()
        pass(MINUTES)
        assertGone()
        assertEquals(listOf("c-1 done"), server.results)
    }

    @Test
    fun `needs no room, neither for the order nor for its result`() = atWork {
        draft(files = mapOf("a.jpg" to noise(100_000)))
        server.packages.reject = { "unknown_form" }
        record()
        sync()
        reopen(unlock = false)
        pass(MINUTES)
        fillDisk { it.startsWith("DELETE") }
        wipe()
        pass(hour)
        device.shown()
        pass(MINUTES)
        assertEquals(listOf(0L, 0L, 0L, 1L), counts("records", "bodies", "chunks", "outbox"))
        assertEquals(1 to 1, state.unsent to state.attention)
        assertNull(row().wrapping)
        assertEquals(listOf("c-1 done"), server.results)
    }

    @Test
    fun `makes everything unreadable even when nothing at all can be written, and goes on when it can`() = atWork {
        draft()
        reopen(unlock = false)
        pass(MINUTES)
        var isFull = true
        fillDisk { !isFull }
        wipe()
        pass(hour)
        device.shown()
        pass(MINUTES)
        assertFalse(Pins.factorOf(person) in phone.keys.names())
        assertEquals(emptyList<String>(), server.results)
        isFull = false
        pass(hour)
        device.shown()
        pass(MINUTES)
        assertEquals(listOf("c-1 done"), server.results)
        assertGone()
    }

    @Test
    fun `needs no room with the store open, and the last photo is still handed in`() = atWork {
        draft(files = mapOf("a.jpg" to noise(100_000)))
        line = noNetwork
        val made = record(files = mapOf("b.jpg" to "the last photo".utf8()))
        direct()
        wipe()
        fillDisk { it.startsWith("DELETE") }
        between(at("PATCH", "/packages") { noNetwork })
        sync()
        assertTrue(state.locked)
        assertNull(row().wrapping)
        assertEquals(listOf(0L, 0L, 0L, 1L), counts("records", "bodies", "chunks", "outbox"))
        direct()
        pass(12 * MINUTES)
        assertEquals(listOf("the last photo"), received(made))
        assertEquals(listOf("c-1 done"), server.results)
        assertGone()
    }

    @Test
    fun `needs no room either when the disk is full from the page on that brings the order`() = atWork {
        draft()
        wipe()
        var hasCome = false
        between(at("GET", "/pull") { next -> { r -> next(r).also { hasCome = true } } })
        fillDisk(isFilled = { hasCome }) { it.startsWith("DELETE") }
        sync()
        assertEquals(listOf("c-1 done"), server.results)
        pass(MINUTES)
        assertGone()
    }

    @Test
    fun `makes an open store unreadable at once, and what the server has goes only once`() = atWork {
        line = noNetwork
        val made = record(files = mapOf("b.jpg" to "the last photo".utf8()))
        draft()
        direct()
        wipe()
        var isFull = true
        fillDisk { !isFull }
        sync()
        // Its receipt could not be stored, nor that the order has come.
        assertEquals(listOf(made.instance), server.packages.stored)
        assertTrue(state.locked)
        assertFalse(Pins.factorOf(person) in phone.keys.names())
        assertEquals(emptyList<String>(), server.results)
        isFull = false
        pass(hour)
        assertEquals(listOf("c-1 done"), server.results)
        assertEquals(1, server.packages.stored.size)
        assertGone()
    }

    @Test
    fun `does not wait for room to report an earlier order once more`() = atWork {
        server.order("c-0", """{"type":"lock"}""")
        repeat(2) { sync() }
        assertEquals(listOf("c-0 done"), server.results)
        // The server names it again, as if it had not heard of the result.
        server.order("c-0", """{"type":"lock"}""")
        wipe()
        var isFull = true
        fillDisk { !isFull }
        sync()
        assertFalse(Pins.factorOf(person) in phone.keys.names())
        isFull = false
        pass(hour)
        device.shown()
        pass(MINUTES)
        assertTrue("c-1 done" in server.results)
        assertGone()
    }

    @Test
    fun `takes the finished records too when the order says so, and the keys once that was heard`() = atWork {
        line = noNetwork
        record()
        direct()
        server.revoke(refused = true)
        wipe(records = "drop")
        between(at("POST", "/checkin") { noNetwork })
        sync()
        assertEquals(listOf(0L), counts("outbox"))
        assertTrue(device.people.value.single().leftover)
        // Closing the app does not end this, nor does an answer that nobody signed.
        reopen(unlock = false)
        direct()
        between(at("POST", "/checkin", always { answer(401, """{"code":"device_revoked"}""") }))
        pass(10 * MINUTES)
        assertEquals(1, device.people.value.size)
        direct()
        pass(hour)
        assertEquals(listOf("c-1 done"), server.results)
        assertTrue(server.packages.records.isEmpty())
        assertGone()
    }

    @Test
    fun `can be ordered again for records that were left the first time`() = atWork {
        line = noNetwork
        record()
        direct()
        server.packages.fail = { "busy" }
        wipe()
        sync()
        assertEquals(listOf("c-1 done"), server.results)
        assertEquals(1 to 0, state.unsent to state.drafts)
        assertTrue(state.locked)
        pass(hour)
        assertEquals(1, state.unsent)
        wipe("c-2", "drop")
        pass(hour)
        assertEquals("c-2 done", server.results.last())
        assertGone()
        assertTrue(server.packages.records.isEmpty())
    }

    @Test
    fun `still keeps large files for Wi-Fi when the person wanted that`() = atWork {
        networkChanged(NetworkFacts(offline = false, metered = true, id = "mobile"))
        vault.setWifiOnly(true)
        val made = record(files = mapOf("video.mp4" to noise(1_100_000)))
        wipe()
        pass(hour)
        assertEquals(1 to true, state.unsent to state.locked)
        assertFalse(made.instance in server.packages.records)
        networkChanged(NetworkFacts(offline = false, metered = false, id = "wifi-1"))
        pass(hour)
        assertTrue(made.instance in server.packages.records)
        assertGone()
    }

    @Test
    fun `lets each record go by a receipt that counts, unless the server may take it later`() = atWork {
        line = noNetwork
        val gone = record()
        val why = mapOf(
            record().instance to "unknown_form",
            record().instance to "not_allowed",
            record().instance to "bad_content"
        )
        direct()
        server.packages.fail = { "busy" }
        wipe()
        sync()
        assertEquals(4, state.unsent)
        // Whatever is not signed changes nothing.
        for (code in listOf("device_revoked", "unknown_device", "account_disabled", "bad_signature")) {
            line = { answer(401, """{"code":"$code"}""") }
            sync()
            assertEquals(4, state.unsent)
        }
        direct()
        server.packages.fail = { null }
        server.packages.reject = { m -> why[m["instance"].asText()] }
        sync()
        assertEquals(setOf(gone.instance), server.packages.records.keys)
        assertEquals(2 to 2, state.unsent to state.attention)
        assertEquals(setOf("unknown_form", "not_allowed"), outbox().map { it.reason }.toSet())
    }

    @Test
    fun `deletes records again that were refused before`() = atWork {
        server.packages.reject = { "bad_content" }
        record()
        sync()
        assertEquals(1, state.attention)
        wipe()
        sync()
        pass(MINUTES)
        assertGone()
    }

    @Test
    fun `goes on after the app died at any step`() = runTest(timeout = 3.minutes) {
        var step = 1
        var isWhole = false
        while (!isWhole) {
            onNewPhone {
                server.addForm("form-1")
                join()
                line = noNetwork
                val made = record(files = mapOf("b.jpg" to "b".utf8()))
                direct()
                wipe()
                var left = step
                killer = { --left == 0 }
                test.launch(start = CoroutineStart.UNDISPATCHED) { engine.sendNow() }
                pass(20_000)
                isWhole = !isDead
                die()
                device.start()
                pass(MINUTES)
                assertGone("step $step")
                assertTrue("step $step", made.instance in server.packages.records)
                assertEquals("step $step", 1, server.packages.stored.size)
                assertTrue("step $step", server.results.isNotEmpty())
            }
            step += if (isWhole) 0 else 2
        }
        assertTrue("$step steps", step > 20)
    }

    @Test
    fun `never happens because of an answer that nobody signed`() = atWork {
        draft()
        for (code in listOf("device_revoked", "unknown_device", "account_disabled", "bad_signature")) {
            line = { answer(401, """{"code":"$code"}""") }
            sync()
            assertEquals(listOf("draft"), states())
        }
        direct()
        val items = """[{"kind":"command","id":"c-1","op":"put","data":{"type":"wipe"}}]"""
        val page = """{"v":1,"site":"${server.id}","reset":false,"more":false,"cursor":"x","items":$items}"""
        between(at("GET", "/pull", always { answer(200, page) }))
        sync()
        assertEquals(Code.BAD_PAGE, state.error)
        assertEquals(listOf("draft"), states())
    }
}
