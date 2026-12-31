// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.phone.NetworkFacts
import io.github.obhijatra.app.sync.device.vault.Meta
import java.io.IOException
import kotlin.time.Duration.Companion.minutes
import kotlinx.coroutines.delay
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** Records of which the server has the answers already, and waits for the files. */
class FilesLeftTest {
    private val mobile = NetworkFacts(offline = false, metered = true, id = "mobile")

    /** As many records with a file of this size, of which only the answers have arrived. */
    private suspend fun Field.answersHaveArrived(count: Int, size: Int): List<Made> {
        line = noNetwork
        val made = List(count) { record(files = mapOf("file" to noise(size, seed = it))) }
        direct()
        between(at("PATCH", "/packages/") { noNetwork })
        sync()
        line = noNetwork
        assertTrue(outbox().all { it.lacksOnlyFiles })
        assertEquals(count, server.packages.manifests().size)
        return made
    }

    /** Large files wait for Wi-Fi from now on, and there is none. */
    private suspend fun Field.filesWait() {
        vault.setWifiOnly(true)
        networkChanged(mobile)
        direct()
        server.log.clear()
        reopen(unlock = true)
    }

    @Test
    fun `go on over a slow line although the app is open for a minute at a time`() = atWork(timeout = 3.minutes) {
        // To name all of them takes longer than that.
        answersHaveArrived(count = 150, size = 20_000)
        repeat(4) {
            val who = person
            die()
            direct()
            between { next -> { r -> delay((r.body?.size ?: 0) * 8L / 16).let { next(r) } } }
            start(who, unlock = true)
            pass(MINUTES)
        }
        assertTrue("${server.packages.records.size}", server.packages.records.size >= 8)
    }

    @Test
    fun `are not named again with every small piece of a large file`() = atWork(timeout = 3.minutes) {
        answersHaveArrived(count = 20, size = 2_000_000)
        direct()
        server.log.clear()
        var named = 0
        between(at("POST", "/packages") { next -> { r -> next(r).also { named += checkNotNull(r.body).size } } })
        // So slow that it does not become good.
        between { next -> { r -> delay((r.body?.size ?: 0) * 8L / 200).let { next(r) } } }
        reopen(unlock = true)
        passInUse(10 * MINUTES)
        val pieces = asked("PATCH /packages/")
        assertTrue("$pieces pieces", pieces in 15..22)
        // All of them once, and one of them before each piece.
        val each = outbox().first().manifest.length + 100
        assertTrue("$named bytes", named <= (20 + pieces) * each)
    }

    @Test
    fun `cost one question an hour while they wait for Wi-Fi`() = atWork(timeout = 3.minutes) {
        answersHaveArrived(count = 5, size = 2_000_000)
        filesWait()
        passInUse(MINUTES)
        assertEquals(1, asked("POST /packages"))
        passInUse(4 * 60 * MINUTES)
        assertTrue("${asked("POST /packages")}", asked("POST /packages") in 4..5)
        assertEquals(0, asked("PATCH /packages/"))
        assertNull(state.error)
    }

    @Test
    fun `are heard of although they wait for Wi-Fi when the server has them after all`() = atWork {
        line = noNetwork
        val made = record(files = mapOf("film.mp4" to noise(2_000_000)))
        direct()
        between(
            at("PATCH", "/packages/") { next ->
                { r -> next(r).also { if (made.instance in server.packages.records) throw IOException("lost") } }
            }
        )
        sync()
        assertEquals(true to 1, (made.instance in server.packages.records) to state.unsent)
        filesWait()
        passInUse(MINUTES)
        assertEquals(0, state.unsent)
    }

    @Test
    fun `do not hide for an hour that the last answer was lost on the way out of the Wi-Fi`() = atWork {
        val made = answersHaveArrived(count = 2, size = 2_000_000).first()
        filesWait()
        passInUse(MINUTES)
        between(
            at("PATCH", "/packages/") { next ->
                { r ->
                    next(r).also {
                        if (made.instance in server.packages.records) {
                            phone.network.facts.value = mobile
                            throw IOException("lost")
                        }
                    }
                }
            }
        )
        networkChanged(NetworkFacts(offline = false, metered = false, id = "wifi"))
        fast()
        passInUse(10 * MINUTES)
        assertEquals(listOf(made.instance), server.packages.records.keys.toList())
        assertEquals(1, state.unsent)
    }

    @Test
    fun `are asked about again soon when the server could not say what became of the last piece`() = atWork {
        line = noNetwork
        val made = record(files = mapOf("film.mp4" to noise(2_000_000)))
        direct()
        between(
            at("PATCH", "/packages/") { next ->
                { r -> next(r).also { if (made.instance in server.packages.records) throw IOException("lost") } }
            }
        )
        // The server has been asked about all of them a moment ago.
        vault.db.write { Meta.lastAskedAll.put(it, phone.now()) }
        sync()
        assertEquals(true to 1, (made.instance in server.packages.records) to state.unsent)
        var isBusy = true
        server.packages.fail = { if (isBusy) "busy".also { isBusy = false } else null }
        filesWait()
        passInUse(3 * MINUTES)
        assertEquals(false to 0, isBusy to state.unsent)
    }

    @Test
    fun `go on in the old order after the last piece of one was lost`() = atWork {
        val made = answersHaveArrived(count = 3, size = 2_000_000)
        direct()
        var isLost = false
        between(
            at("PATCH", "/packages/") { next ->
                { r ->
                    val end = checkNotNull(r.headers["Upload-Offset"]).toInt() + checkNotNull(r.body).size
                    if (end < 2_000_000 || isLost) next(r) else throw IOException("lost").also { isLost = true }
                }
            }
        )
        reopen(unlock = true)
        fast()
        passInUse(30 * MINUTES)
        assertTrue(isLost)
        assertEquals(made.map { it.instance }, server.packages.records.keys.toList())
    }

    @Test
    fun `do not keep the app from handing in the answers again when the server has lost those`() = atWork {
        val made = answersHaveArrived(count = 1, size = 2_000_000).single()
        filesWait()
        passInUse(10 * MINUTES)
        server.packages.forget(outbox().single().id)
        passInUse(HOUR)
        assertEquals(made.instance, server.packages.manifests().single().instance)
        networkChanged(NetworkFacts(offline = false, metered = false, id = "wifi"))
        fast()
        passInUse(5 * MINUTES)
        assertTrue(made.instance in server.packages.records)
    }

    @Test
    fun `a server that was in trouble when it was asked about them is asked again`() = atWork {
        answersHaveArrived(count = 1, size = 2_000_000)
        filesWait()
        direct()
        between(at("POST", "/packages", times(1, always { answer(503, """{"code":"busy"}""") })))
        passInUse(5000)
        assertEquals(DeviceError.Code.BUSY, state.error)
        passInUse(10 * MINUTES)
        assertEquals(1 to null, asked("POST /packages") to state.error)
    }

    @Test
    fun `follow the answers when the server has lost those`() = atWork {
        val made = answersHaveArrived(count = 1, size = 20_000).single()
        server.packages.forget(outbox().single().id)
        direct()
        server.log.clear()
        reopen(unlock = true)
        pass(10_000)
        assertTrue(made.instance in server.packages.records)
        // The content, and the photo.
        assertEquals(1 to 2, asked("POST /packages") to asked("PATCH /packages/"))
    }
}
