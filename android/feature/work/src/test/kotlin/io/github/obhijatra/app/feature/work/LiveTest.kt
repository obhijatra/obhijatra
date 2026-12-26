// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.vault.Topic
import io.github.obhijatra.app.sync.device.vault.json
import kotlinx.coroutines.delay
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** When something is read from the store, and what stays of it. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36])
class LiveTest {
    @get:Rule
    val folder = TemporaryFolder()

    /** Reads take [takes] milliseconds each, and give how many there have been. */
    private class Counted(private val takes: Long) {
        var begun = 0
        var atOnce = 0
        var failure: Exception? = null
        private var now = 0

        suspend fun read(): Int {
            val mine = ++begun
            atOnce = maxOf(atOnce, ++now)
            try {
                delay(takes)
                failure?.let { throw it }
                return mine
            } finally {
                now--
            }
        }
    }

    private fun live(takes: Long = 10, test: suspend AtWork.(Live<Int>, Counted) -> Unit) = atWork(folder) {
        val counted = Counted(takes)
        test(desk.live(desk.scope, Topic.SETTINGS) { counted.read() }, counted)
    }

    private suspend fun AtWork.news(times: Int = 1) = repeat(times) {
        vault.library.setSetting("swipe", "$it")
        delay(5)
    }

    /** How soon it is read again depends on how long that took on the computer that runs this test. */
    private suspend fun Counted.reading(number: Int) {
        while (begun < number) delay(10)
    }

    @Test
    fun `is read once for many news in a row, never twice at a time, and the last news count`() =
        live(takes = 500) { live, counted ->
            watch(live.shown)
            assertEquals(1, live.shown.here())
            news(times = 10)
            delay(60_000)
            assertEquals(2, counted.begun)
            // News that come while it is being read are read as well.
            news()
            counted.reading(3)
            news(times = 3)
            delay(60_000)
            assertEquals(4, counted.begun)
            assertEquals(4, live.shown.value.orNull())
            assertEquals(1, counted.atOnce)
        }

    @Test
    fun `other news and a screen that nobody looks at cost nothing`() = live { live, counted ->
        news()
        delay(60_000)
        assertEquals(0, counted.begun)
        watch(live.shown)
        live.shown.here()
        server.put("message", "m-1", json("""{"title":"T","body":"B","from":"F","at":1}"""))
        engine.sendNow()
        delay(60_000)
        assertEquals(1, counted.begun)
        leave()
        delay(1)
        news(times = 3)
        delay(60_000)
        assertEquals(1, counted.begun)
        // What was read before is there at once, and then what is new.
        val seen = watch(live.shown)
        delay(60_000)
        assertEquals(listOf(Loaded.Here(1), Loaded.Here(2)), seen)
        leave()
        delay(1)
        watch(live.shown)
        delay(60_000)
        assertEquals(2, counted.begun)
    }

    @Test
    fun `what was read stays when it cannot be read again, and says so`() = live { live, counted ->
        counted.failure = DeviceError(Code.DAMAGED)
        watch(live.shown)
        assertEquals(Loaded.Failed("damaged"), live.shown.until { it != Loaded.Soon })
        counted.failure = null
        live.again()
        assertEquals(2, live.shown.here())
        counted.failure = IllegalStateException("a fault in this app")
        news()
        assertEquals(Loaded.Here(2, stale = "unexpected"), live.shown.until { it != Loaded.Here(2) })
        counted.failure = DeviceError(Code.NOT_FOUND)
        news()
        assertEquals(Loaded.Failed("not_found"), live.shown.until { it is Loaded.Failed })
        counted.failure = null
        // Whoever comes back gets another try without asking for it.
        leave()
        delay(1)
        watch(live.shown)
        assertEquals(5, live.shown.here())
    }

    @Test
    fun `nothing is left after a lock, not even of a reading that was going on`() =
        live(takes = 1_000) { live, counted ->
            val seen = watch(live.shown)
            live.shown.here()
            news()
            counted.reading(2)
            vault.lockNow()
            delay(60_000)
            assertEquals(Loaded.Soon, live.shown.value)
            assertTrue(Loaded.Here(2) !in seen)
            live.again()
            delay(60_000)
            assertEquals(2, counted.begun)
        }
}
