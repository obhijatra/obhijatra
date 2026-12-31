// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.SyncState.Activity
import io.github.obhijatra.app.sync.device.phone.NetworkFacts
import io.github.obhijatra.app.sync.device.stability.Connection
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import kotlin.time.Duration.Companion.minutes
import kotlinx.coroutines.delay
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

private const val HOURS = 60 * MINUTES

/**
 * How long something waits after a failure (contracts/osp-v1.md, section 8): never for hours while the line works, and
 * longer and longer while the server is in trouble.
 */
class WaitsTest {
    private val cut: Change = { noNetwork }
    private val proxyFault = always { answer(502, "Bad Gateway") }
    private val tooSlow = always { answer(408, """{"code":"too_slow"}""") }

    /** A line of 60 kbit/s, on which every so many-th exchange of records or files breaks. */
    private fun Field.poorLine(every: Int, how: Change) {
        val perKib = 1024 * 8 / 60L
        between { next ->
            { r ->
                delay((r.body?.size ?: 0) / 1024 * perKib)
                next(r).slowly(pieceTakes = 64 * perKib)
            }
        }
        var asked = 0
        between { next ->
            { r ->
                val isCargo = "/packages" in r.url || "/blobs" in r.url
                (if (isCargo && ++asked % every == 0) how(next) else next)(r)
            }
        }
    }

    /** Lets time pass until it is so, and says how much of it did. */
    private suspend fun Field.timeUntil(isSo: suspend () -> Boolean): Long {
        val start = phone.now()
        while (!isSo() && phone.now() - start < 6 * HOURS) passInUse(5 * MINUTES)
        return phone.now() - start
    }

    private fun recordsGo(how: Change) = atWork(timeout = 3.minutes) {
        line = noNetwork
        repeat(16) { record(files = mapOf("photo.jpg" to noise(150_000, seed = it))) }
        direct()
        poorLine(every = 5, how)
        reopen(unlock = true)
        val took = timeUntil { state.unsent == 0 } / MINUTES
        assertTrue("$took minutes, ${state.unsent} left", took < 120)
        assertEquals(16, server.packages.records.size)
    }

    @Test
    fun `no record waits for hours on a slow line that is cut now and then`() = recordsGo(cut)

    @Test
    fun `no record waits for hours on a slow line on which answers get lost`() = recordsGo(loseAnswer)

    @Test
    fun `no record waits for hours on a slow line when something on the way fails`() = recordsGo(proxyFault)

    @Test
    fun `no record waits for hours on a slow line when a request takes too long`() = recordsGo(tooSlow)

    @Test
    fun `neither does one large file, whose pieces fail on the way`() = atWork(timeout = 3.minutes) {
        line = noNetwork
        record(files = mapOf("video.mp4" to noise(6 shl 20)))
        direct()
        poorLine(every = 4, proxyFault)
        reopen(unlock = true)
        val took = timeUntil { state.unsent == 0 } / MINUTES
        assertTrue("$took minutes", took < 180)
    }

    @Test
    fun `a network that Android had kept from the app is as good as a new one`() = atWork {
        val wifi = phone.network.facts.value
        val made = record()
        for (minutes in listOf(6, 31, 61)) {
            // Data Saver cuts off an app that is not on the screen.
            networkChanged(NetworkFacts(offline = true, metered = false, id = ""))
            line = noNetwork
            record()
            passInUse(minutes * MINUTES)
            direct()
            networkChanged(wifi)
            pass(MINUTES / 2)
            assertEquals("after $minutes minutes", 0, state.unsent)
        }
        assertTrue(made.instance in server.packages.records)
    }

    private fun formFilesCome(how: Change) = atWork(timeout = 3.minutes) {
        val files = List(8) { n -> server.addFile(noise(250_000, seed = n)).toString().dropLast(1) }
        val attachments = files.withIndex().joinToString { (n, f) -> """$f,"name":"$n.jpg","type":"image/jpeg"}""" }
        server.addForm("form-2", """{"attachments":[$attachments]}""")
        poorLine(every = 3, how)
        reopen(unlock = true)
        val took = timeUntil { vault.library.form("form-2")?.ready == "form-2-v1" } / MINUTES
        assertTrue("$took minutes", took < 120)
    }

    @Test
    fun `the files of forms come within hours over a line that is cut now and then`() = formFilesCome(cut)

    @Test
    fun `the files of forms come within hours when something on the way fails`() = formFilesCome(proxyFault)

    // ---- A server in trouble is asked less and less ----

    @Test
    fun `a server that takes no files is asked less and less, although everything else works`() = atWork {
        var tries = 0
        between(at("PATCH", "/packages/", always { answer(503, """{"code":"busy"}""").also { tries++ } }))
        record(files = mapOf("photo.jpg" to noise(300_000)))
        // News come all the time, and are no reason to try the file again.
        for (n in 1..48) {
            if (n % 6 == 0) server.addForm("news-$n")
            passInUse(5 * MINUTES)
        }
        assertEquals(1 to Code.BUSY, state.unsent to state.error)
        assertEquals(9, vault.library.forms().size)
        assertTrue("$tries tries", tries in 5..11)
    }

    @Test
    fun `a server that throws a file away each time it is complete gets it less and less often`() = atWork {
        val size = 400_000
        var thrownAway = 0
        var sent = 0L
        between(
            at("PATCH", "/packages/") { _ ->
                { r ->
                    val have = checkNotNull(r.headers["Upload-Offset"]).toLong() + checkNotNull(r.body).size
                    sent += checkNotNull(r.body).size
                    if (have >= size) thrownAway++
                    answer(200, """{"have":${if (have < size) have else 0},"state":"incomplete"}""")
                }
            }
        )
        record(files = mapOf("photo.jpg" to noise(size)))
        pass(4 * HOURS)
        assertEquals(1, state.unsent)
        assertTrue("$thrownAway times, $sent bytes", thrownAway in 5..11)
    }

    // ---- A long wait ends ----

    /** For hours the checks get through and nothing else does. */
    private fun afterALongWait(then: suspend Field.(made: Made) -> Unit) = atWork(timeout = 1.minutes) {
        line = noNetwork
        val made = record()
        direct()
        between(at("POST", "/packages", proxyFault))
        reopen(unlock = true)
        pass(100 * MINUTES)
        assertTrue(state.nextTry - phone.now() > 20 * MINUTES)
        then(made)
    }

    @Test
    fun `a long wait ends when the app is opened on a network that works`() = afterALongWait { made ->
        direct()
        reopen(unlock = true)
        pass(MINUTES)
        assertEquals(Connection.FAIR, state.connection)
        assertTrue(made.instance in server.packages.records)
    }

    @Test
    fun `it does not end when the phone starts the app to work in the background`() = afterALongWait { made ->
        val nextAt = outbox().single().nextAt
        close()
        direct()
        wake()
        device.sendInBackground()
        assertTrue(made.instance !in server.packages.records)
        phone.sleep(nextAt - phone.now())
        device.sendInBackground()
        assertTrue(made.instance in server.packages.records)
    }

    @Test
    fun `it ends when checks get through again, although nobody reports another network`() = afterALongWait { made ->
        line = noNetwork
        pass(6 * MINUTES)
        assertEquals(Connection.OFFLINE, state.connection)
        assertTrue(state.nextTry - phone.now() > 16 * MINUTES)
        direct()
        // What failed before counts for 10 minutes.
        pass(15 * MINUTES)
        assertTrue(made.instance in server.packages.records)
    }

    @Test
    fun `it ends when the app is opened over a connection that work in the background has found to be good`() =
        atWork(timeout = 1.minutes) {
            line = noNetwork
            val made = record()
            direct()
            between(at("POST", "/packages", always { answer(429, """{"code":"too_many_open"}""") }))
            reopen(unlock = true)
            while (outbox().single().nextAt - phone.now() < 20 * MINUTES) pass(MINUTES)
            val who = person
            close()
            wake()
            direct()
            engine = device.engine(who)
            device.sendInBackground()
            pass(10_000)
            fast()
            assertEquals(Connection.GOOD, engine.monitor.connection.value)
            assertEquals("nobody has opened it", 0, server.packages.records.size)
            start(who, unlock = true)
            pass(MINUTES)
            assertTrue(made.instance in server.packages.records)
        }

    @Test
    fun `it ends when the app is opened although the connection was good already when it began`() = atWork {
        line = noNetwork
        val made = record()
        val who = person
        close()
        wake()
        direct()
        between(at("POST", "/packages", always { answer(429, """{"code":"too_many_open"}""") }))
        engine = device.engine(who)
        // The first visits find it fair, the last ones good.
        repeat(5) {
            device.sendInBackground()
            fast()
        }
        assertEquals(Connection.GOOD, engine.monitor.connection.value)
        assertTrue(outbox().single().nextAt - phone.now() > 10_000)
        direct()
        start(who, unlock = true)
        pass(5000)
        assertTrue(made.instance in server.packages.records)
    }

    @Test
    fun `it ends when other records have shown the connection to be good`() = atWork(timeout = 1.minutes) {
        line = noNetwork
        val made = record()
        direct()
        between(at("POST", "/packages", always { answer(429, """{"code":"too_many_open"}""") }))
        reopen(unlock = true)
        while (outbox().single().nextAt - phone.now() < 20 * MINUTES) passInUse(MINUTES)
        direct()
        record(files = (1..3).associate { "$it.jpg" to noise(500_000, it) })
        pass(10_000)
        assertEquals(Connection.GOOD, state.connection)
        // It is looked at every five minutes.
        pass(5 * MINUTES)
        assertTrue(made.instance in server.packages.records)
    }

    @Test
    fun `on another network a server is asked again when it allows, however long the wait had become`() =
        atWork(timeout = 1.minutes) {
            val busy = answer(503, """{"code":"busy"}""", mapOf("Retry-After" to "90"))
            between(at("POST", "/packages", always { busy }))
            val made = record()
            while (state.nextTry - phone.now() < 20 * MINUTES) passInUse(5000)
            direct()
            networkChanged(NetworkFacts(offline = false, metered = false, id = "office"))
            passInUse(MINUTES)
            assertTrue("not before", made.instance !in server.packages.records)
            // The connection is looked at every five minutes.
            passInUse(5 * MINUTES)
            assertTrue(made.instance in server.packages.records)
        }

    @Test
    fun `it does not end because uploads themselves made the connection look bad`() = afterALongWait { made ->
        val before = asked("POST /packages")
        pass(state.nextTry - phone.now() - MINUTES)
        assertEquals(before to false, asked("POST /packages") to (made.instance in server.packages.records))
    }

    @Test
    fun `sends one by one what failed together, until the server has answered for it`() = atWork {
        line = noNetwork
        repeat(6) { record() }
        pass(MINUTES)
        direct()
        between(at("POST", "/packages", times(1, proxyFault)))
        val together = mutableListOf<Int>()
        between(
            at("POST", "/packages") { next ->
                { r ->
                    together += checkNotNull(r.body).decodeToString().split("\"manifest\"").size - 1
                    next(r)
                }
            }
        )
        sync()
        assertEquals(List(6) { true }, outbox().map { it.alone })
        // The server answers for each of them, and wants the last one later.
        val last = outbox().last().id
        server.packages.fail = { m -> if (last in m.toString()) "busy" else null }
        pass(15 * MINUTES)
        assertEquals(listOf(6) + List(6) { 1 }, together.take(7))
        assertEquals(listOf(last to false), outbox().map { it.id to it.alone })
    }

    @Test
    fun `goes on when the wait is over, however long ago the connection was looked at`() = atWork {
        line = noNetwork
        repeat(6) { record(files = mapOf("photo.jpg" to noise(600_000, seed = it))) }
        direct()
        // 60 kB/s, and after more than a minute the connection breaks once.
        var brokeAt = 0L
        between(
            at("PATCH", "/packages/") { next ->
                { r ->
                    delay(checkNotNull(r.body).size / 60L)
                    if (server.packages.records.size < 5 || brokeAt > 0) {
                        next(r)
                    } else {
                        brokeAt = phone.now()
                        noNetwork(r)
                    }
                }
            }
        )
        reopen(unlock = true)
        val opened = phone.now()
        while (brokeAt == 0L) pass(1000)
        assertTrue("after ${brokeAt - opened} ms", brokeAt - opened in MINUTES..4 * MINUTES)
        pass(MINUTES)
        assertEquals(6, server.packages.records.size)
    }

    @Test
    fun `goes on checking the connection while it waits after a long exchange that broke`() = atWork {
        reopen(unlock = false)
        pass(MINUTES)
        // News come in drop by drop for longer than the time between two checks, and never to an end.
        between(at("GET", "/pull", always { answer(200, "x".repeat(20 * 65_536)).slowly(20_000).cut(19 * 65_536) }))
        vault.unlock(GOOD_PIN)
        quiet()
        while (state.activity != Activity.IDLE || state.nextTry - phone.now() < 14 * MINUTES) passInUse(MINUTES)
        val before = server.log.count { "/hello" in it }
        passInUse(13 * MINUTES)
        assertTrue(server.log.count { "/hello" in it } - before >= 6)
        assertEquals(Connection.FAIR to Code.NO_CONNECTION, state.connection to state.error)
        assertEquals(Activity.IDLE, state.activity)
    }

    @Test
    fun `makes a check that became due in a long exchange right after it`() = atWork {
        reopen(unlock = false)
        pass(MINUTES)
        between(at("GET", "/pull", always { answer(200, "x".repeat(20 * 65_536)).slowly(20_000).cut(19 * 65_536) }))
        vault.unlock(GOOD_PIN)
        passInUse(6 * MINUTES)
        assertEquals(Activity.RECEIVING, state.activity)
        val before = server.log.count { "/hello" in it }
        while (state.activity == Activity.RECEIVING) passInUse(5000)
        passInUse(5000)
        assertTrue(state.nextTry > phone.now())
        assertEquals(before + 3, server.log.count { "/hello" in it })
    }
}
