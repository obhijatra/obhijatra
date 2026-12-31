// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.ErrorFacts
import io.github.obhijatra.app.sync.device.stability.Connection
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/** What may go over which connection, in what sizes, and after what waits (contracts/stability-v1.md). */
class PaceTest {
    private fun leave(connection: Connection, manual: Boolean = false, holdFiles: Boolean = false) =
        Cargo.entries.map { allowed(it, Conditions(connection, manual, holdFiles)) }

    @Test
    fun `lets answers, small files and large files go as the connection allows`() {
        val nothing = List(3) { Leave.NO }
        val all = List(3) { Leave.YES }
        val expected = mapOf(
            Connection.OFFLINE to nothing,
            Connection.CHECKING to nothing,
            Connection.WEAK to nothing,
            Connection.FAIR to listOf(Leave.YES, Leave.YES, Leave.TRICKLE),
            Connection.GOOD to all
        )
        assertEquals(Connection.entries.toSet(), expected.keys)
        for ((connection, leave) in expected) {
            assertEquals("$connection", leave, leave(connection))
            assertEquals("$connection, asked", all, leave(connection, manual = true))
        }
    }

    @Test
    fun `keeps large files, but nothing else, for Wi-Fi if somebody wants that`() {
        val expected = listOf(Leave.YES, Leave.YES, Leave.NO)
        assertEquals(expected, leave(Connection.GOOD, holdFiles = true))
        assertEquals(expected, leave(Connection.GOOD, manual = true, holdFiles = true))
    }

    @Test
    fun `aims at ten seconds per chunk, between 64 KiB and 4 MiB`() {
        var speed = 0.0
        val pace = Pace({ 0 }) { speed }
        for ((kbits, kib) in listOf(0 to 256, 1 to 64, 100 to 122, 1024 to 1250, 100_000 to 4096)) {
            speed = kbits.toDouble()
            assertEquals("$kbits kbit/s", kib * 1024L, pace.chunk)
        }
    }

    /** Requests over a line of 100 Mbit/s, unless told otherwise. */
    private class Requests {
        var now = 0L
        val pace = Pace({ now }) { 100_000.0 }
        val chunk get() = pace.chunk / 1024

        fun fail(e: DeviceError, size: Long = pace.chunk) = pace.begin(size).failed(e)

        /** Returns the size of the next chunk in KiB. */
        fun pass(tookMs: Long = 100, size: Long = pace.chunk): Long {
            val request = pace.begin(size)
            now += tookMs
            request.passed()
            return chunk
        }
    }

    private val lost = DeviceError(Code.NO_CONNECTION, ErrorFacts(status = 0))

    private fun refused(status: Int) = DeviceError(Code.SERVER_ERROR, ErrorFacts(status = status))

    @Test
    fun `halves the chunk after each one that is lost, and what is smallest stays`() = with(Requests()) {
        for (kib in listOf(2048L, 1024, 512, 256, 128, 64, 64)) {
            fail(lost)
            assertEquals(kib, chunk)
        }
    }

    @Test
    fun `takes larger chunks step by step, and for 15 minutes none as large as the one that was lost`() =
        with(Requests()) {
            repeat(6) { fail(lost) }
            // This says nothing about the size.
            fail(lost, size = 1000)
            // The smallest that was lost had 128 KiB.
            repeat(5) { assertEquals(64, pass()) }
            now += 15 * MINUTES
            assertEquals(64, pass(size = 1000))
            // 64 KiB in 8 seconds: twice as much would take too long.
            assertEquals(64, pass(tookMs = 8000))
            assertEquals(128, pass(tookMs = 4000))
            assertEquals(256, pass())
            fail(lost)
            assertEquals(128, pass())
            now += 15 * MINUTES
            for (kib in listOf(256L, 512, 1024, 2048, 4096, 4096)) assertEquals(kib, pass())
        }

    @Test
    fun `halves the chunk also when the server or something on the way loses patience`() {
        for (e in listOf(DeviceError(Code.BUSY, ErrorFacts(status = 408)), refused(504))) {
            with(Requests()) {
                assertEquals("not at once", false, fail(e))
                assertEquals("${e.facts.status}", 2048, chunk)
            }
        }
        for (status in listOf(500, 502)) {
            with(Requests()) {
                fail(refused(status))
                assertEquals("$status", 4096, chunk)
            }
        }
    }

    @Test
    fun `sends nothing larger again than something on the way lets pass, whatever else gets through`() =
        with(Requests()) {
            assertEquals(true, fail(refused(413)))
            assertEquals(true, fail(refused(413)))
            assertEquals(1024, pass())
            pace.networkChanged()
            now += DAYS
            assertEquals("until the app is opened anew", 1024, pass())
            repeat(4) { assertEquals(true, fail(refused(413))) }
            assertEquals(64, chunk)
            assertEquals("nothing smaller is tried", false, fail(refused(413)))
            // The manifest of a record with hundreds of files goes as it is.
            fail(refused(413), size = 250 * 1024)
            assertEquals(64, chunk)
        }

    @Test
    fun `takes a file that is too large in the words of the server for no matter of the pieces`() = with(Requests()) {
        assertEquals(false, fail(DeviceError(Code.REFUSED, ErrorFacts(status = 413, reason = "too_large"))))
        assertEquals(4096, chunk)
    }

    @Test
    fun `learns nothing about sizes from a small request that is lost`() = with(Requests()) {
        fail(lost, size = 2000)
        assertEquals(4096, chunk)
    }

    @Test
    fun `an app that starts again goes on with what was learned, whoever starts it`() {
        val first = Requests()
        first.pass()
        val clock = 1_000_000_000L
        assertNull("nothing yet", first.pace.learned(clock))
        first.fail(refused(413))
        first.fail(lost)
        assertEquals(1024, first.chunk)
        val learned = checkNotNull(first.pace.learned(clock))
        assertNull("nothing new", first.pace.learned(clock))

        fun after(minutes: Long, opened: Boolean = false) = Requests().apply {
            now = 5000
            if (opened) pace.opened()
            pace.recall(learned, clock + minutes * MINUTES)
        }
        with(after(10)) {
            assertEquals(listOf(1024L, 1024L), listOf(chunk, pass()))
            now += 5 * MINUTES
            assertEquals("what a proxy lets pass", 2048, pass())
            assertEquals(2048, pass())
        }
        with(after(10, opened = true)) {
            assertEquals("also in the background from now on", 4096 * 1024L, pace.learned(clock)?.most)
            assertEquals(listOf(1024L, 1024L), listOf(chunk, pass()))
            now += 5 * MINUTES
            assertEquals("the proxy gets another chance", listOf(2048L, 4096L), listOf(pass(), pass()))
        }
        assertEquals(2048, after(20).pass())
        // The clock was set back meanwhile.
        with(after(-DAYS / MINUTES)) {
            assertEquals("once only", clock - DAYS + 15 * MINUTES, pace.learned(clock - DAYS)?.lostUntil)
            now += 15 * MINUTES
            assertEquals(2048, pass())
        }
    }

    @Test
    fun `a request that drags on is remembered as lost, but only until it is through`() = with(Requests()) {
        fun known() = checkNotNull(pace.learned(0)).let { listOf(it.limit, it.lost, it.lostUntil) }
        val request = pace.begin(pace.chunk)
        assertNull(pace.learned(0))
        request.drags()
        assertEquals(listOf(2048 * 1024L, 4096 * 1024L, 15 * MINUTES), known())
        request.ended(isBrokenOff = false)
        request.passed()
        assertEquals(4096 * 1024L, known().first())
        assertEquals(4096, chunk)
        val second = pace.begin(pace.chunk)
        second.drags()
        second.ended(isBrokenOff = true)
        assertEquals(listOf(2048 * 1024L, 4096 * 1024L, 15 * MINUTES), known())
        assertEquals("nor may as large a one go again", 2048, pass())
        with(pace.begin(64 * 1024)) {
            drags()
            ended(isBrokenOff = true)
        }
        assertNull("what is smallest goes again as it is", pace.learned(0))
    }

    @Test
    fun `somebody opens the app while it works in the background, and a proxy gets another chance`() =
        with(Requests()) {
            fail(refused(413))
            fail(lost)
            assertEquals(1024, chunk)
            pace.learned(0)
            pace.opened()
            assertEquals(4096 * 1024L, pace.learned(0)?.most)
            assertEquals("the line does not", 1024, pass())
            now += 15 * MINUTES
            assertEquals(listOf(2048L, 4096L), listOf(pass(), pass()))
        }

    @Test
    fun `tries larger chunks at once on another network, but step by step`() = with(Requests()) {
        repeat(6) { fail(lost) }
        assertEquals(64, pass())
        pace.learned(now)
        pace.networkChanged()
        val learned = checkNotNull(pace.learned(now))
        val later = Requests().apply { pace.recall(learned, this@with.now) }
        assertEquals("also when the app was closed", listOf(64L, 128L), listOf(later.chunk, later.pass()))
        assertEquals(64, chunk)
        for (kib in listOf(128L, 256, 512)) assertEquals(kib, pass())
    }

    @Test
    fun `a request that ends with its network says nothing about the next one`() = with(Requests()) {
        repeat(4) { fail(lost) }
        val request = pace.begin(pace.chunk)
        now += 1000
        pace.networkChanged()
        request.failed(lost)
        assertEquals(128, chunk)
        for (kib in listOf(256L, 512)) assertEquals(kib, pass())
    }

    @Test
    fun `lets a large file trickle in pieces that the line carries in ten seconds, and of 256 KiB at most`() {
        var speed = 0.0
        val pace = Pace({ 0 }) { speed }
        for ((kbits, kib) in listOf(0 to 256, 20 to 64, 100 to 122, 100_000 to 256)) {
            speed = kbits.toDouble()
            assertEquals("$kbits kbit/s", kib * 1024L, pace.trickle)
        }
        pace.begin(pace.trickle).failed(lost)
        assertEquals(128 * 1024L, pace.trickle)
    }

    @Test
    fun `waits 30 seconds, doubling up to 6 hours, spread by 20 per cent`() {
        val seconds = listOf(1, 2, 3, 10, 11, 5000).map { waitAfter(it, 0.5) / 1000 }
        assertEquals(listOf(30L, 60, 120, 15_360, 21_600, 21_600), seconds)
        assertEquals(24_000L, waitAfter(1, 0.0))
        assertEquals(36_000L, waitAfter(1, 1.0))
        assertEquals(90_000L, waitAfter(1, 0.5, 90_000))
        assertEquals(6 * 3_600_000L, waitAfter(1, 0.5, 1_000_000_000_000))
    }

    @Test
    fun `does not wait for ever when the clock was set back`() {
        assertEquals(false, isDue(nextAt = 3_600_000, now = 0))
        assertEquals(true, isDue(nextAt = 30 * DAYS, now = 0))
    }
}
