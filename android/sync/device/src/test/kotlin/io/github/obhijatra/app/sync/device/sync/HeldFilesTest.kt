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

    @Test
    fun `a form says whether a large file of it is still missing`() = atWork({
        describe("""{"media_network":"wifi"}""")
        addForm("photos", """{"attachments":[${attachment("map.jpg", "image/jpeg", addFile(small))}]}""")
    }) {
        networkChanged(mobile)
        val film = attachment("how.mp4", "video/mp4", server.addFile(large))
        val picture = attachment("map.jpg", "image/jpeg", server.addFile(noise(1000)))
        server.addForm("film", """{"attachments":[$film,$picture]}""")
        server.addForm("photos", """{"version_id":"photos-v2","attachments":[$film]}""", "second version")
        engine.sendNow()
        assertEquals(1 to true, state.formFilesMissing to state.largeFormFileMissing)
        val (first, newer) = listOf("film", "photos").map { checkNotNull(vault.library.form(it)) }
        assertEquals(listOf(null, large.size.toLong(), true), first.run { listOf(ready, missing, lacksLargeFile) })
        assertEquals(listOf("photos-v1", true), newer.run { listOf(ready, lacksLargeFile) })
        engine.sendNow(overMobileData = true)
        assertEquals(0 to false, state.formFilesMissing to state.largeFormFileMissing)
        val now = listOf("film", "photos").map { checkNotNull(vault.library.form(it)) }
        assertEquals(listOf("film-v1" to false, "photos-v2" to false), now.map { it.ready to it.lacksLargeFile })
    }
}
