// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.asWhole
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.phone.NetworkFacts
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.PackageState
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** One part of an exchange fails, on the server or on this phone. The other parts go on. */
class BusyServerTest {
    private val photo = noise(300_000)
    private val busy = answer(503, """{"code":"busy"}""", mapOf("Retry-After" to "600"))

    // ---- Records cannot go: news and orders do ----

    private fun hearsOrders(method: String, path: String, refusal: Reply) = atWork({
        addForm("form-1")
        describe("""{"max_offline_days":3}""")
    }) {
        between(at(method, path, always { refusal }))
        val made = List(2) { record(files = mapOf("$it.jpg" to noise(300_000, it))) }
        pass(MINUTES)
        assertEquals(refusal.status, if (state.error == Code.BUSY) 503 else 500)
        server.addMessage("m-1", "The server is full")
        server.order("c-1", """{"type":"lock"}""")
        pass(11 * MINUTES)
        assertEquals("while $method $path gives ${refusal.status}", listOf("c-1 done"), server.results)
        assertFalse(vault.unlocked.value)
        vault.unlock(GOOD_PIN)
        quiet()
        assertEquals(1, vault.library.unread().size)
        // The office sees that something waits here.
        assertEquals(2L, server.devices.values.single().checkIns.last()["unsent"].asWhole())
        // The server is there all the time, so this phone has not been offline for too long.
        pass(5 * DAYS)
        assertFalse(state.offlineTooLong)
        assertTrue(made.none { it.instance in server.packages.records })
        direct()
        sync()
        assertEquals(made.map { it.instance }.toSet(), server.packages.records.keys)
        assertNull(state.error)
        assertEquals(0L, state.nextTry)
    }

    @Test
    fun `hears orders and news while the server has no room for records`() = hearsOrders("POST", "/packages", busy)

    @Test
    fun `hears orders and news while the server has no room for files`() = hearsOrders("PATCH", "/packages/", busy)

    @Test
    fun `hears orders and news while the server stumbles over a record`() =
        hearsOrders("POST", "/packages", answer(500))

    @Test
    fun `asks for room no more often than the server allows, and tells the office soon`() = atWork {
        val tries = mutableListOf<Long>()
        between(
            at(
                "POST",
                "/packages",
                always {
                    tries += phone.now()
                    busy
                }
            )
        )
        val checkIns = asked("POST /checkin")
        record()
        pass(5000)
        assertEquals(checkIns + 1, asked("POST /checkin"))
        passInUse(2 * 60 * MINUTES)
        val gaps = tries.zipWithNext { a, b -> b - a }
        assertTrue("$gaps", gaps.size in 3..12 && gaps.all { it >= 10 * MINUTES })
        // It can still be asked for news every few minutes.
        assertTrue(asked("GET /pull") > 20)
    }

    @Test
    fun `puts off one package when the server says that too much is open, and sends the others`() = atWork {
        line = noNetwork
        val first = record(files = mapOf("a.jpg" to photo))
        val others = listOf(record(files = mapOf("b.jpg" to noise(300_000, 2))), record())
        direct()
        val held = outbox().first().id
        between(
            at(
                "PATCH",
                "/packages/$held",
                always { answer(429, """{"code":"too_many_open"}""", mapOf("Retry-After" to "60")) }
            )
        )
        sync()
        assertEquals(others.map { it.instance }.toSet(), server.packages.records.keys)
        assertEquals(1L, server.devices.values.single().checkIns.last()["unsent"].asWhole())
        val waiting = outbox().single()
        assertEquals("too_many_open" to PackageState.WAITING, waiting.reason to waiting.state)
        assertEquals(Code.BUSY, state.error)
        direct()
        pass(10 * MINUTES)
        assertTrue(first.instance in server.packages.records)
        assertNull(state.error)
    }

    // ---- News cannot be had: records go ----

    private fun recordsGo(trouble: Field.() -> Unit) = atWork {
        passInUse(6 * MINUTES)
        trouble()
        server.addMessage("m-1", "Hello")
        sync()
        assertTrue("${state.error}", state.error != null)
        // The waits have become long by now.
        passInUse(DAYS)
        val made = record(files = mapOf("a.jpg" to photo))
        passInUse(MINUTES)
        assertTrue(made.instance in server.packages.records)
        assertTrue("${state.error}", state.error != null)
        assertFalse("not everything was exchanged", state.lastSync > phone.now() - DAYS)
        direct()
        sync()
        assertNull(state.error)
        assertEquals(1, vault.library.unread().size)
    }

    @Test
    fun `sends a record at once although the news cannot be read`() =
        recordsGo { between(at("GET", "/pull", always { answer(200, "nonsense") })) }

    @Test
    fun `ends the exchange before it leaves a server alone that stumbles over the news`() = atWork {
        passInUse(6 * MINUTES)
        var tries = 0
        between(at("GET", "/pull", always { answer(500).also { tries++ } }))
        val made = record(files = mapOf("a.jpg" to photo))
        pass(5000)
        assertTrue(made.instance in server.packages.records)
        assertEquals(Code.SERVER_ERROR, state.error)
        // It is asked less and less.
        passInUse(DAYS)
        assertTrue("$tries tries", tries in 5..15)
    }

    // ---- Another network ----

    private fun network(id: String, metered: Boolean = false) =
        NetworkFacts(offline = false, metered = metered, id = id)

    @Test
    fun `does not wait out on another network what went wrong on the last`() = atWork {
        networkChanged(network("wifi-1"))
        var tries = 0
        between(
            at(
                "POST",
                "/packages",
                always {
                    tries++
                    answer(502, "<html>")
                }
            )
        )
        val made = record()
        pass(3 * 60 * MINUTES)
        assertTrue(state.nextTry - phone.now() > 10 * MINUTES)
        val before = tries
        // A new guess of the phone at the same network is no reason to begin anew.
        repeat(10) {
            networkChanged(network("wifi-1", metered = it % 2 == 0))
            pass(5000)
        }
        assertEquals(before, tries)
        direct()
        networkChanged(network("wifi-2"))
        pass(10_000)
        assertTrue(made.instance in server.packages.records)
    }

    @Test
    fun `begins anew only once the other network carries something`() = atWork {
        between(at("POST", "/packages") { noNetwork })
        val made = record()
        pass(3 * 60 * MINUTES)
        // Another network, but one that leads nowhere at first.
        line = noNetwork
        networkChanged(network("wifi-2"))
        pass(MINUTES)
        assertTrue(state.nextTry - phone.now() > 10 * MINUTES)
        direct()
        pass(11 * MINUTES)
        assertTrue(made.instance in server.packages.records)
    }
}
