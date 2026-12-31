// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.sync.device.BackgroundResult
import io.github.obhijatra.app.sync.device.phone.NetworkFacts
import io.github.obhijatra.app.sync.device.vault.RecordSummary.State
import io.github.obhijatra.app.sync.device.vault.Tables
import java.io.IOException
import kotlin.time.Duration.Companion.minutes
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** Sending while nobody has the app open, for everyone on the phone and without any PIN. */
class BackgroundTest {
    private val photo = noise(300_000)
    private val video = noise(5 shl 20, seed = 2)

    /** The app was closed while there was no connection. Two hours later it is woken. */
    private suspend fun Field.wakeUp() {
        close()
        direct()
        phone.sleep(120 * MINUTES)
        server.log.clear()
        wake()
    }

    /** Writes down every piece of a file that goes to the server: which file, and from which byte. */
    private fun Field.listenForPieces(): List<String> = mutableListOf<String>().also { pieces ->
        between { next ->
            { r ->
                if (r.method == "PATCH") pieces += "${r.url} ${r.headers["Upload-Offset"]}"
                next(r)
            }
        }
    }

    @Test
    fun `sends the records of everyone from a locked phone without a PIN, fetches news and checks in`() = atWork {
        val first = person
        between(at("POST", "/packages") { noNetwork })
        val a = record(files = mapOf("a.jpg" to photo))
        join()
        val b = listOf(record(), record(files = mapOf("b.jpg" to photo)))
        assertEquals(0, server.packages.records.size)
        server.addMessage("m-1", "Hello")
        wakeUp()
        phone.keys.phoneLocked = true
        val start = phone.now()
        assertEquals(BackgroundResult.DONE, device.sendInBackground())
        assertTrue("${phone.now() - start} ms", phone.now() - start < MINUTES)
        assertEquals((b + a).map { it.instance }.toSet(), server.packages.records.keys)
        assertEquals(2, asked("POST /checkin"))
        assertEquals(listOf(0, 0), server.devices.values.map { it.checkIns.last()["unsent"].toString().toInt() })
        // Whoever opens the app finds everything as it should be, news included.
        phone.keys.phoneLocked = false
        start(first, unlock = true)
        assertEquals(State.SENT, summary(a.id).state)
        sync()
        assertEquals(1, vault.library.unread().size)
    }

    @Test
    fun `does not ask the server again when there is nothing to do and it has just done so`() = atWork {
        wakeUp()
        assertEquals(BackgroundResult.DONE, device.sendInBackground())
        assertEquals(1 to 1, asked("GET /pull") to asked("POST /checkin"))
        server.log.clear()
        pass(MINUTES)
        assertEquals(BackgroundResult.DONE, device.sendInBackground())
        assertEquals(0, asked("GET /pull") + asked("POST /checkin"))
    }

    @Test
    fun `gives up soon without a connection, and says that it has to come back`() = atWork {
        line = noNetwork
        val made = record()
        wakeUp()
        line = noNetwork
        val start = phone.now()
        assertEquals(BackgroundResult.LATER, device.sendInBackground())
        assertTrue("${phone.now() - start} ms", phone.now() - start < MINUTES)
        direct()
        pass(15 * MINUTES)
        assertEquals(BackgroundResult.DONE, device.sendInBackground())
        assertTrue(made.instance in server.packages.records)
    }

    @Test
    fun `sends at the first visit with a connection, however bad it was a moment ago`() = atWork {
        line = noNetwork
        val made = record()
        // The app is not on the screen, but Android has not ended it.
        repeat(3) { assertEquals(BackgroundResult.LATER, device.sendInBackground()) }
        direct()
        pass(MINUTES)
        assertEquals(BackgroundResult.DONE, device.sendInBackground())
        assertTrue(made.instance in server.packages.records)
    }

    @Test
    fun `leaves a busy server alone for as long as it asks`() = atWork {
        line = noNetwork
        val made = record()
        wakeUp()
        between(at("POST", "/packages", times(1, always { answer(503, headers = mapOf("Retry-After" to "3600")) })))
        assertEquals(BackgroundResult.LATER, device.sendInBackground())
        val tries = asked("POST /packages")
        assertEquals(BackgroundResult.LATER, device.sendInBackground())
        assertEquals(tries, asked("POST /packages"))
        pass(61 * MINUTES)
        assertEquals(BackgroundResult.DONE, device.sendInBackground())
        assertTrue(made.instance in server.packages.records)
    }

    @Test
    fun `sends a large file piece by piece, also over several visits`() = atWork {
        line = noNetwork
        val made = record(files = mapOf("video.mp4" to video))
        wakeUp()
        var visits = 0
        do {
            visits++
            val result = device.sendInBackground()
            pass(15 * MINUTES)
        } while (result == BackgroundResult.LATER && visits < 50)
        assertTrue("$visits visits", made.instance in server.packages.records)
        assertEquals(1, server.packages.stored.size)
    }

    @Test
    fun `gets a photo over a line that cuts long requests, although the app is ended after every visit`() = atWork {
        line = noNetwork
        val made = record(files = mapOf("photo.jpg" to noise(900_000)))
        close()
        direct()
        val lost = mutableListOf<Int>()
        between { next ->
            { r ->
                val size = r.body?.size ?: 0
                if (size > 150_000) {
                    lost += size
                    delay(30_000)
                    throw IOException("connection reset")
                }
                next(r)
            }
        }
        var visits = 0
        do {
            visits++
            wake()
            val result = device.sendInBackground()
            close()
            phone.sleep(20 * MINUTES)
        } while (result == BackgroundResult.LATER && visits < 20)
        assertTrue("$visits visits, lost $lost", made.instance in server.packages.records)
        // After more than 15 minutes twice as much may be tried again.
        assertTrue("$visits visits, lost $lost", lost.size <= visits)
        wake()
    }

    @Test
    fun `gets a photo over a line that goes silent, although Android stops every visit after a minute`() = atWork {
        line = noNetwork
        val made = record(files = mapOf("photo.jpg" to noise(900_000)))
        wakeUp()
        val lost = mutableListOf<Int>()
        between { next ->
            { r ->
                val size = r.body?.size ?: 0
                if (size > 100_000) {
                    lost += size / 1024
                    awaitCancellation()
                }
                delay(size / 4L)
                next(r)
            }
        }
        var visits = 0
        do {
            // The app itself goes on living, which is why nothing is read from the store again.
            val work = test.launch { device.sendInBackground() }
            pass(MINUTES)
            work.cancelAndJoin()
            phone.sleep(5 * MINUTES)
        } while (made.instance !in server.packages.records && ++visits < 15)
        assertEquals("$visits visits", listOf(256, 128), lost)
        assertTrue(made.instance in server.packages.records)
    }

    /** No piece of a file arrives, for the reason that [answer] gives. Notes the size of each in KiB. */
    private fun Field.noPieces(answer: suspend (size: Int) -> Reply): MutableList<Int> =
        mutableListOf<Int>().also { sizes ->
            between(
                at("PATCH", "/packages/") {
                    { r ->
                        val size = checkNotNull(r.body).size
                        sizes += size / 1024
                        answer(size)
                    }
                }
            )
        }

    @Test
    fun `whoever opens the app goes on with the small requests that the background came to`() = atWork {
        line = noNetwork
        val made = record(files = mapOf("photo.jpg" to noise(900_000)))
        wakeUp()
        val pieces = noPieces { throw IOException("connection reset") }
        repeat(2) {
            device.sendInBackground()
            close()
            wake()
        }
        assertEquals(listOf(256, 128), pieces)
        start(person, unlock = true)
        pass(10_000)
        assertEquals(listOf(256, 128, 64), pieces)
        close()
        wake()
        direct()
        assertEquals(BackgroundResult.DONE, device.sendInBackground())
        assertTrue(made.instance in server.packages.records)
    }

    @Test
    fun `a proxy that refused large requests gets another chance when somebody opens the app, and only then`() =
        atWork {
            line = noNetwork
            record(files = mapOf("photo.jpg" to noise(900_000)))
            wakeUp()
            val pieces = noPieces { size -> if (size > 100_000) answer(413, "<html>") else throw IOException("reset") }

            suspend fun after(work: suspend () -> Unit): List<Int> {
                pieces.clear()
                work()
                return pieces.take(3)
            }
            val again = listOf(256, 128, 64)
            assertEquals(again, after { device.sendInBackground() })
            close()
            wake()
            assertEquals(listOf(64), after { device.sendInBackground() })
            // The app is still there, and waits after the last failure.
            val opening = suspend {
                start(person, unlock = true)
                pass(2 * MINUTES)
            }
            assertEquals(again, after(opening))
            close()
            wake()
            assertEquals(listOf(64), after { device.sendInBackground() })
            close()
            wake()
            assertEquals(again, after(opening))
        }

    @Test
    fun `what a proxy lets pass is known at the next visit, although Android stopped the last one half-way`() = atWork {
        line = noNetwork
        record(files = mapOf("photo.jpg" to noise(900_000)))
        wakeUp()
        val pieces = mutableListOf<Int>()
        between(
            at("PATCH", "/packages/") { next ->
                { r ->
                    val size = checkNotNull(r.body).size
                    pieces += size / 1024
                    delay(3000)
                    if (size > 100_000) answer(413, "<html>") else next(r)
                }
            }
        )
        repeat(2) {
            val work = test.launch { device.sendInBackground() }
            pass(30_000)
            work.cancelAndJoin()
            die()
        }
        assertEquals("$pieces", listOf(256, 128), pieces.filter { it > 64 })
        assertTrue("$pieces", pieces.size > 8)
    }

    @Test
    fun `keeps large files for Wi-Fi when the person wanted that`() = atWork {
        networkChanged(NetworkFacts(offline = false, metered = true, id = "mobile"))
        vault.setWifiOnly(true)
        line = noNetwork
        val small = record()
        val large = record(files = mapOf("video.mp4" to noise(1_100_000)))
        wakeUp()
        line = noNetwork
        assertEquals("the small ones wait, too", BackgroundResult.LATER, device.sendInBackground())
        direct()
        assertEquals(BackgroundResult.NEEDS_WIFI, device.sendInBackground())
        assertEquals(setOf(small.instance), server.packages.records.keys)
        val asked = server.log.size
        assertEquals(BackgroundResult.NEEDS_WIFI, device.sendInBackground())
        assertTrue("${server.log.size - asked} requests", server.log.size - asked < 10)
        networkChanged(NetworkFacts(offline = false, metered = false, id = "wifi-1"))
        while (device.sendInBackground() == BackgroundResult.LATER) pass(15 * MINUTES)
        assertTrue(large.instance in server.packages.records)
    }

    @Test
    fun `comes back soon when only the last answer about a film was lost on the way out of the Wi-Fi`() = atWork {
        val wifi = phone.network.facts.value
        vault.setWifiOnly(true)
        line = noNetwork
        val film = record(files = mapOf("video.mp4" to noise(1_100_000)))
        wakeUp()
        between(
            at("PATCH", "/packages/") { next ->
                { r ->
                    next(r).also {
                        if (film.instance in server.packages.records) {
                            phone.network.facts.value = NetworkFacts(offline = false, metered = true, id = "mobile")
                            throw IOException("connection reset")
                        }
                    }
                }
            }
        )
        while (film.instance !in server.packages.records) {
            assertEquals(wifi, phone.network.facts.value)
            assertEquals(BackgroundResult.LATER, device.sendInBackground())
            pass(15 * MINUTES)
        }
        assertEquals(BackgroundResult.DONE, device.sendInBackground())
    }

    @Test
    fun `hands in the answers again in the visit in which it hears that it has to`() = atWork {
        networkChanged(NetworkFacts(offline = false, metered = true, id = "mobile"))
        vault.setWifiOnly(true)
        line = noNetwork
        val film = record(files = mapOf("video.mp4" to noise(1_100_000)))
        val correction = record(corrects = film.id)
        wakeUp()
        // The second time they are known to wait for Wi-Fi, and have been asked about.
        repeat(2) { assertEquals(BackgroundResult.NEEDS_WIFI, device.sendInBackground()) }
        server.packages.forget()
        server.order("c-1", """{"type":"resend","since":0}""")
        pass(6 * MINUTES)
        // The correction waits for the film, and is no reason to wake the phone before there is Wi-Fi.
        assertEquals(BackgroundResult.NEEDS_WIFI, device.sendInBackground())
        assertEquals(listOf(film.instance), server.packages.manifests().map { it["instance"].asText() })
        val waiting = look(person) { Tables.outbox.all(it) }.associate { it.instance to it.inDoubt }
        assertEquals(mapOf(film.instance to false, correction.instance to true), waiting)
    }

    @Test
    fun `is safe while the app is open and sends as well`() = atWork {
        val made = List(20) { n ->
            line = noNetwork
            record(files = mapOf("$n.jpg" to photo)).also { direct() }
        }
        val pieces = listenForPieces()
        val visits = List(3) { test.async { device.sendInBackground() } }
        val button = test.async { sync() }
        assertEquals(setOf(BackgroundResult.DONE), visits.awaitAll().toSet())
        button.await()
        assertEquals(made.map { it.instance }.toSet(), server.packages.records.keys)
        assertEquals(20, server.packages.stored.size)
        assertTrue(pieces.size >= made.size)
        assertEquals("nothing goes twice", pieces.distinct(), pieces)
        assertEquals(0, state.unsent)
    }

    @Test
    fun `keeps what was sent when the system ends it half-way`() = atWork {
        line = noNetwork
        val made = List(10) { record(files = mapOf("a.jpg" to noise(300_000, seed = it))) }
        wakeUp()
        between { next -> { r -> delay(2000).let { next(r) } } }
        val pieces = listenForPieces()
        val work = test.launch { device.sendInBackground() }
        pass(20_000)
        work.cancelAndJoin()
        val before = pieces.size
        assertTrue("$before pieces", before in 1..9)
        // Nothing goes on after that by itself, because nobody has opened the app.
        pass(10 * MINUTES)
        assertEquals(before, pieces.size)
        assertEquals(BackgroundResult.DONE, device.sendInBackground())
        assertEquals(made.map { it.instance }.toSet(), server.packages.records.keys)
        assertTrue("at most the piece that was on its way goes twice", pieces.size - pieces.distinct().size <= 1)
    }

    @Test
    fun `carries out an order to wipe, hands in the last records and leaves nothing behind`() = atWork {
        draft()
        line = noNetwork
        val made = record(files = mapOf("a.jpg" to "the last photo".utf8()))
        server.order("c-1", """{"type":"wipe","records":"send"}""")
        wakeUp()
        assertEquals(BackgroundResult.DONE, device.sendInBackground())
        quiet()
        assertEquals(listOf("the last photo"), received(made))
        assertEquals(listOf("c-1 done"), server.results)
        assertEquals(1, phone.databases.names().size)
        assertEquals(1, phone.keys.names().size)
    }

    @Test
    fun `sends each record once although the app dies at any step`() = runTest(timeout = 3.minutes) {
        var step = 1
        var isWhole = false
        while (!isWhole) {
            onNewPhone {
                server.addForm("form-1")
                join()
                line = noNetwork
                val made = listOf(record(files = mapOf("a.jpg" to "photo".utf8())), record())
                wakeUp()
                var left = step
                killer = { --left == 0 }
                try {
                    device.sendInBackground()
                } catch (_: Died) {
                    // As it should be.
                }
                isWhole = !isDead
                die()
                assertEquals("step $step", BackgroundResult.DONE, device.sendInBackground())
                assertEquals("step $step", made.map { it.instance }.sorted(), server.packages.stored.sorted())
                start(person, unlock = true)
                assertEquals("step $step", listOf("sent", "sent"), states())
            }
            step += if (isWhole) 0 else 2
        }
        assertTrue("$step steps", step > 20)
    }
}
