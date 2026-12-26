// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import kotlin.time.Duration.Companion.minutes
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertTrue
import org.junit.Test

/** With random faults every finished record arrives exactly once, with its files, and is never lost. */
class StormTest {
    private fun storm(seed: Int, records: Int): Map<String, Int> {
        val struck = mutableMapOf<String, Int>()
        runTest(timeout = 8.minutes) {
            onNewPhone {
                server.addForm("form-1")
                val settings = """{"settings":{"auto_send":false,"keep_sent_days":30,"allow_edit_sent":true}}"""
                server.addForm("by-hand", settings, "two")
                join()
                val storm = Storm(this, seed)
                storm.play(records)
                struck += storm.struck
            }
        }
        return struck
    }

    @Test
    fun `many short stories`() {
        for (seed in 1..STORIES) storm(seed, records = 12)
    }

    @Test
    fun `a long story of some hundred records`() {
        val struck = storm(seed = 2026, records = 300)
        for (kind in listOf("death", "full disk", "reboot", "busy", "clock back", "clock forward") +
            (0..10).map { "line $it" }) {
            assertTrue("$kind: $struck", (struck[kind] ?: 0) > 2)
        }
    }

    private companion object {
        const val STORIES = 20
    }
}
