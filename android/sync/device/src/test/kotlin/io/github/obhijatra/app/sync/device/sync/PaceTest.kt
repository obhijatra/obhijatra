// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.stability.Connection
import org.junit.Assert.assertEquals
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

    @Test
    fun `halves the chunk after each one that is lost`() {
        val pace = Pace({ 0 }) { 100_000.0 }
        for (kib in listOf(2048, 1024, 512, 256, 128, 64, 64)) {
            pace.failed(pace.chunk)
            assertEquals(kib * 1024L, pace.chunk)
        }
        pace.passed()
        assertEquals(4096 * 1024L, pace.chunk)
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
