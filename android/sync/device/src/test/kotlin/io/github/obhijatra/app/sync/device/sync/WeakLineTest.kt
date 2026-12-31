// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.phone.NetworkFacts
import java.io.IOException
import java.util.Base64
import kotlin.time.Duration.Companion.minutes
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.delay
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** Lines that carry a little and then break, that stand still, or that take many seconds for every answer. */
class WeakLineTest {
    private val mobile = NetworkFacts(offline = false, metered = true, id = "mobile")

    /** A line that breaks as soon as one request is larger than this. */
    private fun Field.breaksAfter(bytes: Int): List<Int> = mutableListOf<Int>().also { sizes ->
        between { next ->
            { r ->
                val size = r.body?.size ?: 0
                if (r.method == "POST" || r.method == "PATCH") sizes += size
                if (size > bytes) {
                    delay(20_000)
                    throw IOException("connection reset")
                }
                next(r)
            }
        }
    }

    /** Answers of about 8 kB that cannot be made smaller. */
    private fun answers(n: Int): String =
        "<data><name>${Base64.getEncoder().encodeToString(noise(6000, seed = n))}</name></data>"

    @Test
    fun `carries small records over a line that breaks early`() = atWork(timeout = 3.minutes) {
        line = noNetwork
        repeat(40) { n -> record { answers(n) } }
        direct()
        val sizes = breaksAfter(100_000)
        repeat(5) { sync() }
        assertEquals("$sizes", 40, server.packages.records.size)
        // Each request that is lost was paid for, so there are few of them.
        assertTrue("$sizes", sizes.count { it > 100_000 } <= 2)
    }

    @Test
    fun `carries them by itself as well`() = atWork(timeout = 3.minutes) {
        line = noNetwork
        repeat(40) { n -> record { answers(n) } }
        direct()
        breaksAfter(100_000)
        reopen(unlock = false)
        pass(30 * MINUTES)
        assertEquals(40, server.packages.records.size)
    }

    @Test
    fun `sends answers that are too large for such a line in pieces`() = atWork {
        line = noNetwork
        val made = record { "<data>${Base64.getEncoder().encodeToString(noise(55_000))}</data>" }
        direct()
        breaksAfter(70_000)
        repeat(4) { sync() }
        assertTrue(made.instance in server.packages.records)
    }

    @Test
    fun `does not forget what the line can carry because a small photo got through`() = atWork(timeout = 3.minutes) {
        line = noNetwork
        repeat(40) { n -> record(files = mapOf("a.jpg" to noise(20_000, seed = n))) { answers(n) } }
        direct()
        val sizes = breaksAfter(100_000)
        repeat(5) { sync() }
        assertEquals("$sizes", 40, server.packages.records.size)
        assertTrue("$sizes", sizes.count { it > 100_000 } <= 2)
    }

    @Test
    fun `carries a photo over it within minutes`() = atWork(timeout = 3.minutes) {
        line = noNetwork
        val made = record(files = mapOf("a.jpg" to noise(300_000)))
        direct()
        breaksAfter(100_000)
        reopen(unlock = false)
        pass(15 * MINUTES)
        assertTrue(made.instance in server.packages.records)
    }

    @Test
    fun `carries a photo although it never carries the news, and the app is ended after every try`() = atWork {
        line = noNetwork
        val made = record(files = mapOf("a.jpg" to noise(300_000)))
        repeat(60) { server.addMessage("m-$it", "a".repeat(5000)) }
        direct()
        between(
            at("GET", "/pull") { next ->
                { r -> next(r).let { if (it.body.size > 100_000) it.slowly(1000).cut(100_000) else it } }
            }
        )
        repeat(2) {
            val who = person
            die()
            start(who, unlock = true)
            pass(20_000)
        }
        assertTrue(made.instance in server.packages.records)
        assertEquals(0, vault.library.unread().size)
        direct()
        sync()
        assertEquals(60, vault.library.unread().size)
    }

    @Test
    fun `carries news although it never carries a file`() = atWork {
        line = noNetwork
        record(files = mapOf("a.jpg" to noise(300_000)))
        server.addMessage("m-1", "Hello")
        direct()
        between(at("PATCH", "/packages/") { noNetwork })
        between(at("GET", "/pull", times(1) { noNetwork }))
        reopen(unlock = true)
        passInUse(10 * MINUTES)
        assertEquals(1, vault.library.unread().size)
    }

    /** News in answers larger than this do not arrive, and it is noted how large those were. */
    private fun Field.losesNewsAbove(bytes: Int, how: (Reply) -> Reply): List<Int> = mutableListOf<Int>().also { lost ->
        between(
            at("GET", "/pull") { next ->
                { r -> next(r).let { if (it.body.size > bytes) how(it).also { _ -> lost += it.body.size } else it } }
            }
        )
    }

    @Test
    fun `carries news in smaller pages`() = atWork {
        line = noNetwork
        repeat(60) { server.addMessage("m-$it", "a".repeat(5000)) }
        direct()
        val lost = losesNewsAbove(100_000) { it.slowly(1000).cut(100_000) }
        reopen(unlock = true)
        // Two of three requests that fail make the connection look bad for ten minutes.
        passInUse(20 * MINUTES)
        assertEquals("$lost", 60, vault.library.unread().size)
        // The last one was a try whether twice as many would come now.
        assertEquals("$lost", 4, lost.size)
    }

    @Test
    fun `carries them also when the app is ended each time before a page that stands still is given up`() = atWork {
        line = noNetwork
        repeat(60) { server.addMessage("m-$it", "a".repeat(5000)) }
        var sittings = 0
        do {
            val who = person
            die()
            direct()
            losesNewsAbove(100_000) { it.cut(100_000, stalls = true) }
            start(who, unlock = true)
            pass(MINUTES)
        } while (vault.library.unread().size < 60 && ++sittings < 10)
        assertTrue("$sittings", sittings <= 4)
    }

    @Test
    fun `does not ask again and again for pages as large as one that was lost`() = atWork(timeout = 1.minutes) {
        line = noNetwork
        repeat(900) { server.addMessage("m-$it", "a".repeat(800)) }
        direct()
        val lost = losesNewsAbove(150_000) { it.cut(150_000) }
        reopen(unlock = true)
        passInUse(5 * MINUTES)
        assertEquals(900, vault.library.unread().size)
        assertEquals("$lost", 1, lost.size)
    }

    @Test
    fun `asks for as many news as ever on a line that loses an answer now and then whatever its size`() =
        atWork(timeout = 1.minutes) {
            line = noNetwork
            repeat(3000) { server.addMessage("m-$it", "Hello") }
            direct()
            var pages = 0
            between(
                at("GET", "/pull") { next -> { r -> if (++pages % 4 == 0) throw IOException("lost") else next(r) } }
            )
            reopen(unlock = true)
            passInUse(10 * MINUTES)
            assertEquals(3000, vault.library.unread().size)
            assertTrue("$pages pages", pages <= 30)
        }

    @Test
    fun `nor for fewer because the app is ended each time in the middle of many`() = atWork(timeout = 1.minutes) {
        line = noNetwork
        repeat(2000) { server.addMessage("m-$it", "a".repeat(800)) }
        val first = List(4) {
            val who = person
            die()
            direct()
            val pages = mutableListOf<String>()
            between(
                at("GET", "/pull") { next ->
                    { r ->
                        pages += r.url.substringAfter("limit=")
                        next(r).also { delay(it.body.size * 8L / 64) }
                    }
                }
            )
            start(who, unlock = true)
            pass(MINUTES)
            pages.first()
        }
        assertEquals(List(4) { "100" }, first)
    }

    /** Step by step: nobody knows whether this one is better. */
    @Test
    fun `sends large requests again on another network`() = atWork(timeout = 3.minutes) {
        line = noNetwork
        repeat(20) { n -> record { answers(n) } }
        direct()
        breaksAfter(100_000)
        repeat(2) { sync() }
        line = noNetwork
        networkChanged(mobile)
        repeat(40) { n -> record { answers(20 + n) } }
        direct()
        val sizes = breaksAfter(1_000_000)
        networkChanged(NetworkFacts(offline = false, metered = false, id = "office"))
        pass(10_000)
        assertEquals(60, server.packages.records.size)
        assertTrue("$sizes", sizes.first() < 100_000 && sizes.indexOfFirst { it > 200_000 } == 2)
    }

    @Test
    fun `does not wait half an hour for a piece that stands still`() = atWork(timeout = 3.minutes) {
        fast()
        line = noNetwork
        record(files = mapOf("video.mp4" to noise(20 shl 20, seed = 4)))
        direct()
        fast()
        var stands = false
        var pieces = 0
        between(
            at("PATCH", "/packages/") { next ->
                { r ->
                    if (stands) awaitCancellation()
                    delay((r.body?.size ?: 0) / 1000L)
                    if (++pieces == 4) stands = true
                    next(r)
                }
            }
        )
        val button = test.async { sync() }
        pass(MINUTES)
        assertTrue(stands)
        stands = false
        networkChanged(mobile)
        val second = record()
        pass(5 * MINUTES)
        assertTrue(second.instance in server.packages.records)
        button.await()
    }

    @Test
    fun `sends on a line on which every answer takes many seconds, when the person asks`() =
        atWork(timeout = 3.minutes) {
            line = noNetwork
            val made = record()
            phone.sleep(20 * MINUTES)
            direct()
            between { next -> { r -> delay(15_000).let { next(r) } } }
            sync()
            assertTrue(made.instance in server.packages.records)
        }

    @Test
    fun `joins a server on such a line`() = withNewPhone(timeout = 3.minutes) {
        server.addForm("form-1")
        between { next -> { r -> delay(15_000).let { next(r) } } }
        join()
        assertNull(state.error)
        assertEquals(1, vault.library.forms().size)
    }
}
