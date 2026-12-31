// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.hex
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.phone.NetworkFacts
import kotlin.time.Duration.Companion.minutes
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.delay
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** What does not get through goes in smaller requests (contracts/osp-v1.md, section 8, "Waiting after a failure"). */
class SizesTest {
    private val photo = noise(2_500_000)

    /** The line takes this long for a request, and carries none for longer than [longest]. Notes the size of each. */
    private fun Field.impatient(kbits: Int, longest: Long = 30_000, how: Change = { noNetwork }) = Sizes().also { s ->
        between { next ->
            val broken = how(next)
            val it: Line = { r ->
                val size = r.body?.size ?: 0
                val needs = size * 8L / kbits
                if (size > 2000) s.all += size
                if (needs > longest) s.lost += size
                delay(minOf(needs, longest))
                (if (needs > longest) broken else next)(r)
            }
            it
        }
    }

    private class Sizes {
        val all = mutableListOf<Int>()
        val lost = mutableListOf<Int>()
    }

    /** Lets time pass until everything is sent, and says how many minutes it took. */
    private suspend fun Field.untilSent(): Long {
        val start = phone.now()
        while (state.unsent > 0 && phone.now() - start < 6 * 60 * MINUTES) passInUse(5 * MINUTES)
        return (phone.now() - start) / MINUTES
    }

    private fun long(n: Int) = "<data><name>${hex(noise(5000, seed = n))}</name></data>"

    // ---- A line that carries no request for longer than 30 seconds ----

    private fun manyRecords(most: Int, how: Change) = atWork(timeout = 3.minutes) {
        line = noNetwork
        repeat(40) { n -> record { long(n) } }
        direct()
        // At 60 kbit/s about 220 KB get through in one request.
        val sizes = impatient(kbits = 60, how = how)
        reopen(unlock = true)
        val took = untilSent()
        assertTrue("$took minutes, ${sizes.lost} lost", took < 60)
        assertEquals(40, server.packages.records.size)
        assertTrue("${sizes.all}", sizes.all.size < most)
    }

    @Test
    fun `many records arrive although one request with all of them is too much for the line`() =
        manyRecords(most = 20) { noNetwork }

    @Test
    fun `many records arrive although the server loses patience with one request for all of them`() =
        manyRecords(most = 20, always { answer(408, """{"code":"too_slow"}""") })

    /** That looks like a fault of the server, which one of the records may cause, so each of them goes alone. */
    @Test
    fun `many records arrive although something on the way loses patience with one request for all of them`() =
        manyRecords(most = 45, always { answer(504, "Gateway Time-out") })

    @Test
    fun `a large photo arrives, and holds up no record that is finished meanwhile`() = atWork(timeout = 3.minutes) {
        line = noNetwork
        record(files = mapOf("photo.jpg" to photo))
        direct()
        impatient(kbits = 60)
        reopen(unlock = true)
        repeat(4) {
            passInUse(20 * MINUTES)
            val made = record()
            var waited = 0
            while (made.instance !in server.packages.records) passInUse(MINUTES).also { waited++ }
            assertTrue("$waited minutes", waited <= 10)
        }
        val took = untilSent()
        assertTrue("$took minutes", took < 120)
    }

    @Test
    fun `does not send again and again what a very slow line cannot carry`() = atWork(timeout = 3.minutes) {
        line = noNetwork
        record(files = mapOf("photo.jpg" to noise(1_000_000)))
        direct()
        val sizes = impatient(kbits = 27)
        reopen(unlock = true)
        val took = untilSent()
        assertTrue("$took minutes", took < 60)
        assertTrue("${sizes.all}, lost ${sizes.lost}", sizes.all.size < 25 && sizes.lost.size < 6)
    }

    @Test
    fun `the photos of a form come in smaller pieces, too`() = atWork(timeout = 3.minutes) {
        fast()
        val file = server.addFile(noise(3 shl 20)).toString().dropLast(1)
        server.addForm("form-2", """{"attachments":[$file,"name":"a.jpg","type":"image/jpeg"}]}""")
        val asked = mutableListOf<Long>()
        between(
            at("GET", "/blobs/") { next ->
                { r ->
                    val (from, to) = checkNotNull(r.headers["Range"]).removePrefix("bytes=").split('-')
                    val size = to.toLong() - from.toLong() + 1
                    asked += size
                    // Something on the way loses patience before the server has said a word.
                    if (size > 600_000) answer(504, "Gateway Time-out") else next(r)
                }
            }
        )
        sync()
        assertEquals(Code.SERVER_ERROR, state.error)
        passInUse(20 * MINUTES)
        assertEquals("$asked", "form-2-v1", vault.library.form("form-2")?.ready)
        assertNull(state.error)
        assertTrue("$asked", asked.count { it > 600_000 } <= 3)
    }

    @Test
    fun `mobile data that come back after a gap are still the line that broke`() = atWork(timeout = 3.minutes) {
        fun mobile(n: Int) = NetworkFacts(offline = false, metered = true, id = "mobile $n")
        val gap = NetworkFacts(offline = true, metered = false, id = "")
        networkChanged(mobile(0))
        line = noNetwork
        repeat(80) { n -> record { long(n) } }
        direct()
        val sizes = impatient(kbits = 27)
        for (n in 1..6) {
            networkChanged(gap)
            networkChanged(mobile(n))
            passInUse(2 * MINUTES)
        }
        assertTrue("lost ${sizes.lost} of ${sizes.all}", sizes.lost.size <= 2)
        assertTrue(server.packages.records.size > 60)
    }

    /** Whatever the network is called, what is larger than [most] gets lost. Notes the size of each request. */
    private fun Field.cuts(most: Int) = Sizes().also { s ->
        between { next ->
            { r ->
                val size = r.body?.size ?: 0
                if (size > 2000) s.all += size
                if (size > most) {
                    s.lost += size
                    delay(20_000)
                }
                delay(size / 20L)
                (if (size > most) noNetwork else next)(r)
            }
        }
    }

    @Test
    fun `everything gets over mobile data that cut large requests and are gone now and then`() =
        atWork(timeout = 3.minutes) {
            fun mobile(n: Int) = NetworkFacts(offline = false, metered = true, id = "mobile $n")
            val gap = NetworkFacts(offline = true, metered = false, id = "")
            networkChanged(mobile(0))
            line = noNetwork
            repeat(20) { n -> record(files = mapOf("photo.jpg" to noise(300_000, seed = n))) { long(n) } }
            direct()
            val sizes = cuts(most = 150_000)
            var gaps = 0
            do {
                networkChanged(gap)
                networkChanged(mobile(++gaps))
                passInUse(2 * MINUTES)
            } while (state.unsent > 0 && gaps < 30)
            assertEquals("after $gaps gaps: ${sizes.all}", 20, server.packages.records.size)
            // After a gap a larger one may go again, which costs one request each time, and never two.
            assertTrue("$gaps gaps, lost ${sizes.lost}", sizes.lost.size <= gaps + 1)
        }

    // ---- Requests that have shown what they need ----

    @Test
    fun `a photo gets through when the app is only opened for three minutes at a time`() = atWork(timeout = 3.minutes) {
        line = noNetwork
        val made = record(files = mapOf("photo.jpg" to noise(1_000_000)))
        direct()
        // About 100 KB get through in one request.
        val sizes = impatient(kbits = 32, longest = 25_000)
        var sittings = 0
        do {
            reopen(unlock = true)
            passInUse(3 * MINUTES)
        } while (state.unsent > 0 && ++sittings < 15)
        assertTrue("$sittings sittings: ${sizes.all}", made.instance in server.packages.records)
        assertTrue("${sizes.lost}", sizes.lost.size < 6)
    }

    @Test
    fun `it does also when the app is ended each time before a line that has gone silent is given up`() =
        atWork(timeout = 3.minutes) {
            line = noNetwork
            val made = record(files = mapOf("photo.jpg" to noise(1_000_000)))
            direct()
            // About 100 KB get through in one request. Of a larger one nothing is heard any more.
            val sizes = impatient(kbits = 32, longest = 25_000) { { awaitCancellation() } }
            var sittings = 0
            do {
                val who = person
                die()
                start(who, unlock = true)
                passInUse(MINUTES)
            } while (state.unsent > 0 && ++sittings < 15)
            assertTrue("$sittings sittings: ${sizes.all}", made.instance in server.packages.records)
            assertEquals(listOf(256, 128), sizes.lost.map { it / 1024 })
        }

    @Test
    fun `large pieces go again soon after a poor line was left for a good one`() = atWork(timeout = 3.minutes) {
        networkChanged(NetworkFacts(offline = false, metered = true, id = "mobile"))
        line = noNetwork
        record(files = mapOf("video.mp4" to noise(12 shl 20)))
        direct()
        impatient(kbits = 32, longest = 25_000)
        reopen(unlock = true)
        passInUse(5 * MINUTES)
        direct()
        val sizes = proxy(most = Int.MAX_VALUE)
        networkChanged(NetworkFacts(offline = false, metered = false, id = "office"))
        pass(5000)
        fast()
        passInUse(MINUTES)
        assertEquals("$sizes", 0, state.unsent)
        assertTrue("$sizes", sizes.first() <= 128 * 1024 && sizes.size < 15)
    }

    @Test
    fun `a record goes in pieces when it is too much together with what is said about it`() =
        atWork(timeout = 3.minutes) {
            line = noNetwork
            // Sealed about 57 KB, which would be 78 KB in one request with the manifest.
            record { "<data><name>${hex(noise(28_000))}</name></data>" }
            repeat(3) { record() }
            direct()
            // About 75 KB get through in one request.
            val sizes = impatient(kbits = 20)
            reopen(unlock = true)
            val took = untilSent()
            assertEquals("${sizes.all}", 4, server.packages.records.size)
            assertTrue("$took minutes, lost ${sizes.lost}", took < 60 && sizes.lost.size < 4)
        }

    // ---- Something on the way takes no large requests ----

    /** A proxy in front of the server, which knows nothing of the words of the protocol. */
    private fun Field.proxy(most: Int): List<Int> = mutableListOf<Int>().also { sizes ->
        between { next ->
            { r ->
                val size = r.body?.size ?: 0
                if (size > 2000) sizes += size
                if (size > most) answer(413, "<h1>Request Entity Too Large</h1>") else next(r)
            }
        }
    }

    @Test
    fun `a photo gets past a proxy that takes at most 1 MiB, without a wait`() = atWork(timeout = 3.minutes) {
        fast()
        line = noNetwork
        record(files = mapOf("photo.jpg" to noise(5_000_000)))
        direct()
        fast()
        val sizes = proxy(most = 1 shl 20)
        sync()
        assertEquals("$sizes", 0 to null, state.unsent to state.error)
        assertEquals("$sizes", 2, sizes.count { it > 1 shl 20 })
        record(files = mapOf("photo.jpg" to noise(5_000_000, seed = 2)))
        sync()
        assertEquals("nothing larger goes again: $sizes", 2, sizes.count { it > 1 shl 20 })
        assertEquals(0, state.unsent)
    }

    @Test
    fun `so does a piece of a large file on a fair connection`() = atWork(timeout = 3.minutes) {
        line = noNetwork
        record(files = mapOf("video.mp4" to noise(1_200_000)))
        direct()
        val sizes = proxy(most = 100_000)
        reopen(unlock = true)
        pass(20_000)
        assertEquals("$sizes", listOf(256, 128, 64), sizes.filter { it % 1024 == 0 }.map { it / 1024 }.take(3))
        assertEquals(1, outbox().single().parts.count { it.have == 65_536L })
    }

    @Test
    fun `records that were too much together go in smaller requests at once`() = atWork(timeout = 3.minutes) {
        line = noNetwork
        repeat(40) { n -> record { long(n) } }
        // Alone it is too much for one request, so its answers go in pieces.
        val large = record { "<data><name>${hex(noise(60_000))}</name></data>" }
        direct()
        val sizes = proxy(most = 100_000)
        sync()
        assertEquals("$sizes", 41, server.packages.records.size)
        assertTrue(large.instance in server.packages.records)
        assertNull(state.error)
        assertTrue("$sizes", sizes.size < 20 && sizes.count { it > 100_000 } <= 2)
    }

    @Test
    fun `a record that was to go whole goes in pieces when less turns out to get through before its turn`() =
        atWork(timeout = 3.minutes) {
            line = noNetwork
            // In pieces of 256 KiB, the first of which is too large.
            record { "<data><name>${hex(noise(150_000))}</name></data>" }
            repeat(8) { n -> record { long(n) } }
            // About 160 KB in one request, too much to go with the others.
            record { "<data><name>${hex(noise(60_000))}</name></data>" }
            direct()
            val sizes = proxy(most = 150_000)
            sync()
            assertEquals("$sizes", 10, server.packages.records.size)
            assertEquals("$sizes", listOf(256 * 1024), sizes.filter { it > 150_000 })
        }

    @Test
    fun `a record that is too much even without its answers waits alone`() = atWork(timeout = 3.minutes) {
        line = noNetwork
        val many = (1..100).associate { "photo-$it.jpg" to noise(10, seed = it) }
        val large = record(files = many)
        val small = record()
        direct()
        proxy(most = 10_000)
        sync()
        assertEquals(setOf(small.instance), server.packages.records.keys)
        assertEquals(1 to Code.SERVER_ERROR, state.unsent to state.error)
        direct()
        sync()
        assertTrue(large.instance in server.packages.records)
    }

    @Test
    fun `other files go in large pieces after the server has refused one as too large`() = atWork(timeout = 3.minutes) {
        fast()
        between(at("PATCH", "/packages/", always { answer(413, """{"code":"too_large"}""") }))
        record(files = mapOf("video.mp4" to noise(6 shl 20)))
        pass(20_000)
        assertEquals(1 to Code.REFUSED, state.unsent to state.error)
        direct()
        val sizes = proxy(most = Int.MAX_VALUE)
        record(files = mapOf("video.mp4" to noise(6 shl 20, seed = 2)))
        val took = untilSent()
        assertTrue("$took minutes", took < 60)
        assertEquals("$sizes", 4 shl 20, sizes.max())
        assertTrue("$sizes", sizes.size < 12)
    }
}
