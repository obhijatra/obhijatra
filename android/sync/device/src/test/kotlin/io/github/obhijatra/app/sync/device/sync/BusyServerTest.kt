// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.asWhole
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.phone.NetworkFacts
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.PackageState
import kotlin.time.Duration.Companion.minutes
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

    /** Days with a question every few minutes: that takes a slow computer more than a moment. */
    private fun hearsOrders(method: String, path: String, refusal: Reply) = atWork({
        addForm("form-1")
        describe("""{"max_offline_days":3}""")
    }, timeout = 2.minutes) {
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
    fun `hears news every few minutes also from a server that can write nothing down for hours`() = atWork {
        for (path in listOf("/packages", "/checkin")) between(at("POST", path, always { busy }))
        record()
        passInUse(12 * 60 * MINUTES)
        val before = asked("GET /pull")
        server.addMessage("m-1", "The server is full")
        passInUse(11 * MINUTES)
        assertEquals(1, vault.library.unread().size)
        assertTrue(asked("GET /pull") - before in 2..3)
    }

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
        val soon = record()
        passInUse(5000)
        assertTrue(soon.instance in server.packages.records)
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

    @Test
    fun `sends a record at once although the server cannot give news`() =
        recordsGo { between(at("GET", "/pull", always { answer(502, "Bad Gateway") })) }

    @Test
    fun `sends a record at once although the office cannot be told how the phone is doing`() =
        recordsGo { between(at("POST", "/checkin", always { answer(500) })) }

    @Test
    fun `a check-in that did not work is made again soon, also when nothing else is to be done`() = atWork {
        passInUse(6 * MINUTES)
        between(at("POST", "/checkin", times(2, always { answer(500) })))
        val made = record()
        pass(5000)
        assertTrue(made.instance in server.packages.records)
        assertEquals(Code.SERVER_ERROR, state.error)
        val before = server.devices.values.single().checkIns.size
        // Two waits, and then the next regular look at the connection.
        pass(6 * MINUTES)
        assertEquals(before + 1, server.devices.values.single().checkIns.size)
        assertEquals(null to 0L, state.error to state.nextTry)
        assertTrue(state.lastSync > phone.now() - 6 * MINUTES)
        val requests = server.log.size
        passInUse(30 * MINUTES)
        assertEquals("then nothing is to be done", requests, server.log.size)
    }

    @Test
    fun `the office hears that nothing waits any more although the line broke when it was told`() = atWork {
        passInUse(6 * MINUTES)
        between(at("POST", "/packages", times(1, always { answer(503) })))
        record()
        pass(3000)
        val told = server.devices.values.single().checkIns
        assertEquals(1L, told.last()["unsent"].asWhole())
        between(at("POST", "/checkin", times(1) { noNetwork }))
        pass(MINUTES)
        assertEquals(1L to 1, told.last()["unsent"].asWhole() to server.packages.records.size)
        // Two waits, the second of them after a check that is made at once.
        pass(2 * MINUTES)
        assertEquals(0L, told.last()["unsent"].asWhole())
        assertEquals(null to 0L, state.error to state.nextTry)
        assertTrue(state.lastSync > phone.now() - 3 * MINUTES)
        val requests = server.log.size
        passInUse(30 * MINUTES)
        assertEquals("then nothing is to be done", requests, server.log.size)
    }

    @Test
    fun `a server that never takes a check-in costs less and less while nothing else is to be done`() = atWork {
        passInUse(6 * MINUTES)
        var tries = 0
        between(at("POST", "/checkin", always { answer(500).also { tries++ } }))
        record()
        pass(12 * 60 * MINUTES)
        assertTrue("$tries tries", tries in 8..14)
        assertTrue("${server.log.size} requests", asked("GET /hello") < 4 * tries + 20)
    }

    @Test
    fun `news and reports that a server cannot take are tried less and less while records go`() = atWork {
        val asked = mutableMapOf("/pull" to 0, "/checkin" to 0)
        for ((path, method) in listOf("/pull" to "GET", "/checkin" to "POST")) {
            between(at(method, path, always { answer(502, "Bad Gateway").also { asked.merge(path, 1, Int::plus) } }))
        }
        // Wanted from the beginning, so that a long wait for them is there when the records are finished.
        reopen(unlock = true)
        repeat(4) {
            passInUse(40 * MINUTES)
            val made = record()
            passInUse(2 * MINUTES)
            assertTrue(made.instance in server.packages.records)
        }
        assertTrue("$asked", asked.values.all { it in 5..14 })
    }

    @Test
    fun `says when news are tried again only while nothing waits to be sent`() = atWork {
        between(at("GET", "/pull", always { answer(502, "Bad Gateway") }))
        server.addForm("form-2")
        reopen(unlock = true)
        passInUse(20 * MINUTES)
        assertEquals(Code.SERVER_ERROR, state.error)
        assertTrue(state.nextTry > phone.now())
        between(at("POST", "/packages", always { answer(429, """{"code":"too_many_open"}""") }))
        record()
        pass(MINUTES)
        assertEquals("it waits by itself", 1 to 0L, state.unsent to state.nextTry)
    }

    @Test
    fun `news that come page by page arrive, although something on the way fails after each`() =
        atWork(timeout = 1.minutes) {
            repeat(32) { server.addForm("news-$it") }
            server.largestPage = 1
            var asked = 0
            between(
                at("GET", "/pull") { next -> { r -> if (++asked % 2 == 0) answer(504, "Time-out") else next(r) } }
            )
            reopen(unlock = true)
            passInUse(2 * 60 * MINUTES)
            assertEquals("after $asked tries", 33, vault.library.forms().size)
        }

    @Test
    fun `news are asked for again within two minutes when the first tries fail`() = atWork {
        server.addForm("form-2")
        between(at("GET", "/pull", always { answer(502, "Bad Gateway") }))
        reopen(unlock = true)
        pass(5000)
        direct()
        assertEquals(Code.SERVER_ERROR, state.error)
        assertTrue(state.nextTry - phone.now() > 5000)
        passInUse(2 * MINUTES)
        assertEquals(null to 0L, state.error to state.nextTry)
        assertEquals(2, vault.library.forms().size)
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
