// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.phone.NetworkFacts
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** Screens can tell what waits for Wi-Fi from what waits for something else. */
class HeldFilesTest {
    private val wifi = NetworkFacts(offline = false, metered = false, id = "wifi-1")
    private val mobile = NetworkFacts(offline = false, metered = true, id = "mobile")

    /** 1 MiB, and one byte more. */
    private val small = noise(1 shl 20)
    private val large = noise((1 shl 20) + 1, seed = 2)

    @Test
    fun `that large files wait is known at once when the rule, the wish or the network changes`() = atWork {
        assertFalse(state.holdsLargeFiles)
        networkChanged(mobile)
        pass(1000)
        assertFalse(state.holdsLargeFiles)
        server.describe("""{"media_network":"wifi"}""")
        sync()
        assertTrue(state.holdsLargeFiles)
        networkChanged(wifi)
        pass(1000)
        assertFalse(state.holdsLargeFiles)
        server.describe("{}")
        sync()
        networkChanged(mobile)
        vault.setWifiOnly(true)
        pass(1000)
        assertTrue(state.holdsLargeFiles)
        reopen(unlock = false)
        assertTrue(state.holdsLargeFiles)
        vault.setWifiOnly(false)
        pass(1000)
        assertFalse(state.holdsLargeFiles)
    }

    @Test
    fun `only a record with a large file that has not arrived has something to wait for`() = atWork {
        networkChanged(mobile)
        vault.setWifiOnly(true)
        line = noNetwork
        // Together they are more than 1 MiB, but none of them waits.
        val photos = record(files = (1..4).associate { "photo-$it.jpg" to noise(300_000, seed = it) })
        val film = record(files = mapOf("film.mp4" to large))
        pass(1000)
        assertEquals(listOf(false, true), listOf(photos, film).map { progress(it.id)?.hasLargeFile })
        direct()
        engine.sendNow()
        assertTrue(photos.instance in server.packages.records)
        assertEquals(listOf(null, true), listOf(photos, film).map { progress(it.id)?.hasLargeFile })
        engine.sendNow(overMobileData = true)
        assertTrue(film.instance in server.packages.records)
    }
}
