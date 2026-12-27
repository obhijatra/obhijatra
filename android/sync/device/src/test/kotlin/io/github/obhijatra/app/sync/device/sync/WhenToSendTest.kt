// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.core.crypto.asWhole
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.phone.NetworkFacts
import io.github.obhijatra.app.sync.device.stability.Connection
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.Tables
import io.github.obhijatra.app.sync.device.vault.assertFails
import kotlin.time.Duration.Companion.minutes
import kotlinx.coroutines.delay
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** When something is sent, how long copies are kept, and what the office hears of the phone. */
class WhenToSendTest {
    private val photo = noise(300_000)
    private val video = noise(5 shl 20, seed = 2)
    private val wifi = NetworkFacts(offline = false, metered = false, id = "wifi-1")
    private val mobile = NetworkFacts(offline = false, metered = true, id = "mobile")

    @Test
    fun `waits longer after every failure, and begins anew when the person asks`() = atWork {
        line = noNetwork
        val made = record()
        direct()
        // The connection check works, but the server cannot store anything.
        val tries = mutableListOf<Long>()
        between(
            at(
                "POST",
                "/packages",
                always {
                    tries += phone.now()
                    answer(500)
                }
            )
        )
        reopen(unlock = false)
        pass(60 * MINUTES)
        val gaps = tries.zipWithNext { a, b -> (b - a) / 1000 }
        assertTrue("$gaps", gaps.size in 4..11)
        assertTrue("$gaps", gaps.zipWithNext().all { (a, b) -> b >= a - 1 })
        assertEquals(Code.SERVER_ERROR to 1, state.error to state.unsent)
        assertTrue(state.nextTry > phone.now())
        assertTrue(checkNotNull(progress(made.id)).nextAt > phone.now())
        val before = tries.size
        sync()
        assertEquals(before + 1, tries.size)
        direct()
        sync()
        assertNull(state.error)
        assertEquals(0 to 0L, state.unsent to state.nextTry)
    }

    @Test
    fun `waits as long as the server asks`() = atWork {
        var tries = 0
        between(
            at(
                "POST",
                "/packages",
                always {
                    tries++
                    answer(503, headers = mapOf("Retry-After" to "1200"))
                }
            )
        )
        record()
        pass(5000)
        assertEquals(1 to Code.BUSY, tries to state.error)
        pass(9 * MINUTES)
        // A better connection is no reason to ask earlier: the server is what is slow.
        networkChanged(mobile)
        pass(9 * MINUTES)
        assertEquals(1, tries)
        pass(5 * MINUTES)
        assertEquals(2, tries)
    }

    /** Whoever comes back from a village without a line does not wait for hours at the office. */
    @Test
    fun `begins anew on another network after a line that broke again and again`() = atWork {
        var tries = 0
        between(at("POST", "/packages") { _ -> { r -> noNetwork(r).also { tries++ } } })
        record()
        pass(2 * 60 * MINUTES)
        assertTrue(state.nextTry - phone.now() > 10 * MINUTES)
        direct()
        networkChanged(mobile)
        pass(10_000)
        assertEquals(1, server.packages.stored.size)
    }

    @Test
    fun `sends nothing without a network, and everything as soon as there is one`() = atWork {
        line = noNetwork
        networkChanged(NetworkFacts(offline = true, metered = false, id = ""))
        val made = record()
        pass(30 * MINUTES)
        assertEquals(Connection.OFFLINE to 1, state.connection to state.unsent)
        direct()
        networkChanged(wifi)
        pass(10_000)
        assertTrue(made.instance in server.packages.records)
    }

    @Test
    fun `sends answers and small files on a fair connection, and a large file bit by bit`() = atWork {
        pass(20 * MINUTES)
        reopen(unlock = true)
        pass(5000)
        assertEquals(Connection.FAIR, state.connection)

        class Piece(val at: Long, val size: Int)
        val sent = mutableMapOf<String, MutableList<Piece>>()
        between(
            at("PATCH", "/packages/") { next ->
                { r ->
                    sent.getOrPut(r.url) { mutableListOf() } += Piece(phone.now(), checkNotNull(r.body).size)
                    delay(12_000) // about 175 kbit/s
                    next(r)
                }
            }
        )
        val large = record(files = mapOf("video.mp4" to video))
        val small = record(files = mapOf("photo.jpg" to photo))
        pass(3 * MINUTES)
        assertTrue(small.instance in server.packages.records)
        assertFalse(large.instance in server.packages.records)
        assertEquals(Connection.FAIR, state.connection)
        val pieces = sent.values.first { it.size > 3 }
        // What this line carries in ten seconds, and never more than 256 KiB.
        assertTrue("${pieces.map { it.size }}", pieces.all { it.size in (129 shl 10)..(256 shl 10) })
        assertTrue(pieces.zipWithNext { a, b -> b.at - a.at }.all { it >= 30_000 })
        // "Send now" does not wait.
        sync()
        assertTrue(large.instance in server.packages.records)
    }

    @Test
    fun `sends by itself only what the form lets it`() = atWork({
        addForm("form-1", """{"settings":{"auto_send":false,"keep_sent_days":30,"allow_edit_sent":false}}""")
    }) {
        record()
        pass(30 * MINUTES)
        assertEquals(0 to 1, server.packages.records.size to state.unsent)
        sync()
        assertEquals(1, server.packages.records.size)
    }

    @Test
    fun `goes by what the form says when a record is finished, whatever its version said before`() = atWork {
        val made = draft()
        pass(MINUTES)
        val settings = """"settings":{"auto_send":false,"keep_sent_days":2,"allow_edit_sent":false}"""
        server.addForm("form-1", """{"version_id":"form-1-v2",$settings}""", "<h:html>the second</h:html>")
        sync()
        engine.finalise(made.id)
        pass(5 * MINUTES)
        assertEquals(0 to true, server.packages.records.size to progress(made.id)?.byHand)
        sync()
        assertEquals(listOf("sent"), states())
        // What the form says later does not count for it any more.
        server.addForm("form-1", """{"version_id":"form-1-v3"}""", "<h:html>the third</h:html>")
        sync()
        phone.sleep(3 * DAYS)
        reopen(unlock = true)
        pass(1000)
        assertEquals(emptyList<String>(), states())
    }

    @Test
    fun `sends a record again by itself that the server asks for, and keeps it no longer than before`() = atWork({
        addForm("form-1", """{"settings":{"auto_send":false,"keep_sent_days":2,"allow_edit_sent":false}}""")
    }) {
        record()
        sync()
        assertEquals(1, server.packages.manifests().size)
        server.addForm("form-1", """{"settings":{"auto_send":false,"keep_sent_days":30,"allow_edit_sent":false}}""")
        server.order("c-1", """{"type":"resend","since":0}""")
        // The order comes while the app is locked, and is carried out as soon as it can be.
        pass(20 * MINUTES)
        vault.unlock(GOOD_PIN)
        pass(MINUTES)
        assertEquals(2 to listOf("sent"), server.packages.manifests().size to states())
        phone.sleep(3 * DAYS)
        reopen(unlock = true)
        pass(1000)
        assertEquals(emptyList<String>(), states())
    }

    @Test
    fun `keeps files over 1 MiB for Wi-Fi when the administrator wants that`() = atWork({
        addForm("form-1")
        describe("""{"media_network":"wifi"}""")
    }) {
        networkChanged(mobile)
        val withPhoto = record(files = mapOf("photo.jpg" to photo))
        val withVideo = record(files = mapOf("video.mp4" to video))
        pass(30 * MINUTES)
        assertTrue(withPhoto.instance in server.packages.records)
        assertFalse(withVideo.instance in server.packages.records)
        // Also not with "Send now", unless the person says so.
        engine.sendNow()
        assertFalse(withVideo.instance in server.packages.records)
        networkChanged(wifi)
        pass(20 * MINUTES)
        assertTrue(withVideo.instance in server.packages.records)
    }

    /** Unlike the web app, which looks at the network once at the beginning. */
    @Test
    fun `stops a large file when the phone goes over to mobile data in the middle`() = atWork({
        addForm("form-1")
        describe("""{"media_network":"wifi"}""")
    }) {
        line = noNetwork
        val made = record(files = mapOf("video.mp4" to video))
        direct()
        var pieces = 0
        between(
            at("PATCH", "/packages/") { next ->
                { r -> next(r).also { if (++pieces == 2) phone.network.facts.value = mobile } }
            }
        )
        engine.sendNow()
        assertEquals(2, pieces)
        pass(30 * MINUTES)
        assertEquals(2, pieces)
        networkChanged(wifi)
        pass(20 * MINUTES)
        assertTrue(made.instance in server.packages.records)
    }

    @Test
    fun `keeps files over 1 MiB for Wi-Fi when the person wants that, also while locked`() = atWork {
        networkChanged(mobile)
        vault.setWifiOnly(true)
        val made = record(files = mapOf("video.mp4" to video))
        reopen(unlock = false)
        pass(30 * MINUTES)
        assertFalse(made.instance in server.packages.records)
        vault.setWifiOnly(false)
        pass(20 * MINUTES)
        assertTrue(made.instance in server.packages.records)
    }

    @Test
    fun `works while the store is locked, also after a restart`() = atWork {
        line = noNetwork
        val made = record(files = mapOf("photo.jpg" to photo))
        reopen(unlock = false)
        quiet()
        assertEquals(true to 1, state.locked to state.unsent)
        // On mobile data too, because the administrator has nothing against it.
        networkChanged(mobile)
        direct()
        pass(10 * MINUTES)
        assertTrue(made.instance in server.packages.records)
        assertEquals(true to 0, state.locked to state.unsent)
        vault.unlock(GOOD_PIN)
        assertEquals(listOf("sent"), states())
    }

    @Test
    fun `deletes the copy of a sent record when its time has come, with or without a connection`() = atWork({
        addForm("form-1", """{"settings":{"auto_send":true,"keep_sent_days":2,"allow_edit_sent":false}}""")
    }) {
        record(files = mapOf("photo.jpg" to photo))
        sync()
        line = noNetwork
        phone.sleep(47 * 60 * MINUTES)
        reopen(unlock = true)
        quiet()
        assertEquals(listOf("sent"), states())
        phone.sleep(2 * 60 * MINUTES)
        reopen(unlock = true)
        pass(1000)
        assertEquals(emptyList<String>(), states())
        // The form's own file is still there.
        assertEquals(1, vault.db.read { Tables.chunks.files(it) }.size)
    }

    @Test
    fun `deletes it as soon as it is sent when the form says so`() = atWork({
        addForm("form-1", """{"settings":{"auto_send":true,"keep_sent_days":0,"allow_edit_sent":false}}""")
    }) {
        val made = record(files = mapOf("photo.jpg" to photo))
        sync()
        assertTrue(made.instance in server.packages.records)
        vault.records.purge()
        assertEquals(emptyList<String>() to 0, states() to state.unsent)
    }

    @Test
    fun `tells the administrators what is still unsent`() = atWork {
        draft()
        server.packages.reject = { "too_large" }
        record()
        val made = phone.now()
        sync()
        val told = server.devices.values.single().checkIns.last()
        assertEquals("0.1.0", told["app"].asText())
        assertEquals(listOf(1L, 1L, made), listOf("unsent", "drafts", "oldest_unsent").map { told[it].asWhole() })
        assertEquals("[]", told["commands"].toString())
    }

    @Test
    fun `says when the clock is wrong`() = atWork {
        assertEquals(null to false, state.clockSkewMs to state.offlineTooLong)
        server.ahead = 3 * DAYS
        sync()
        sync()
        assertEquals(-3 * DAYS, state.clockSkewMs)
    }

    @Test
    fun `opens the store after too long without news only once there are some again`() = atWork({
        addForm("form-1")
        describe("""{"max_offline_days":3}""")
    }) {
        line = noNetwork
        val made = record()
        phone.sleep(3 * DAYS - MINUTES)
        reopen(unlock = true)
        phone.sleep(2 * MINUTES)
        reopen(unlock = false)
        pass(1000)
        assertTrue(state.offlineTooLong)
        // Not a try of the PIN: nobody has looked at it.
        repeat(12) { assertFails(Code.OFFLINE_TOO_LONG) { vault.unlock(GOOD_PIN) } }
        // Records go although the server does not tell anything.
        direct()
        between(at("GET", "/pull", always { answer(500) }))
        sync()
        assertTrue(made.instance in server.packages.records)
        assertTrue(state.offlineTooLong)
        direct()
        sync()
        assertEquals(false to true, state.offlineTooLong to state.locked)
        assertNull(state.error)
        vault.unlock(GOOD_PIN)
        assertEquals(listOf("sent"), states())
    }
}
