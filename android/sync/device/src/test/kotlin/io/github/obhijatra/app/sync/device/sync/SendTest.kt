// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.Kind
import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.core.crypto.fromBase64url
import io.github.obhijatra.app.core.crypto.parseStrictObject
import io.github.obhijatra.app.core.crypto.sha256
import io.github.obhijatra.app.core.crypto.sign
import io.github.obhijatra.app.core.crypto.text
import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.RecordProgress.State
import io.github.obhijatra.app.sync.device.phone.TestKey
import io.github.obhijatra.app.sync.device.stability.Connection
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.json
import io.github.obhijatra.app.sync.device.vault.with
import java.io.IOException
import java.util.Base64
import kotlin.time.Duration.Companion.minutes
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.launch
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** Sending what is finished, over connections that break and to servers that refuse. */
class SendTest {
    private val photo = noise(300_000)
    private val video = noise(5 shl 20, seed = 2)

    private fun payloadOf(message: String) = parseStrictObject(checkNotNull(fromBase64url(message.split('.')[1])))

    @Test
    fun `sends a record as soon as it is finished`() = atWork {
        pass(MINUTES)
        val seen = linkedSetOf<State>()
        val watching = test.launch(start = CoroutineStart.UNDISPATCHED) {
            engine.state.collect { s -> seen += s.progress.values.map { it.state } }
        }
        val made = record(files = mapOf("photo.jpg" to photo))
        // Long enough for the screen to be told.
        between { next ->
            { r ->
                kotlinx.coroutines.delay(1000)
                next(r)
            }
        }
        pass(20_000)
        watching.cancel()
        assertTrue(made.instance in server.packages.records)
        assertEquals(setOf(State.WAITING, State.SENDING), seen)
        assertEquals(0, state.unsent)
        assertNull(state.error)
    }

    @Test
    fun `sends many small records in few requests`() = atWork {
        line = noNetwork
        repeat(60) { record() }
        direct()
        server.log.clear()
        pass(1000)
        assertEquals(60, state.unsent)
        sync()
        assertEquals(60, server.packages.records.size)
        // The first requests stay small until the speed is known.
        assertTrue(asked("POST /packages") < 5)
        assertEquals(0, state.unsent)
    }

    @Test
    fun `uploads files and large answers in pieces, and goes on where it stopped`() = atWork(timeout = 2.minutes) {
        line = noNetwork
        val xml = "<data>${Base64.getEncoder().encodeToString(noise(500_000))}</data>"
        val made = record(files = mapOf("video.mp4" to video, "photo.jpg" to photo)) { xml }
        direct()
        val sizes = outbox().single().parts.map { it.size }
        var patches = 0
        var arrived = 0L
        between(
            at("PATCH", "/packages/") { next ->
                { r ->
                    if (++patches % 4 == 0) throw IOException("connection reset")
                    next(r).also { arrived += checkNotNull(r.body).size }
                }
            }
        )
        sync()
        assertEquals(Code.NO_CONNECTION, state.error)
        val before = checkNotNull(progress(made.id))
        assertEquals(State.WAITING, before.state)
        assertTrue(before.sent > 500_000)
        assertTrue(before.size > video.size + photo.size)
        // The app is closed. What the server has does not go up again.
        reopen(unlock = false)
        quiet()
        assertEquals(before.sent, progress(made.id)?.sent)
        // Three pieces arrive before one is lost, and what got lost halves the next ones, down to 64 KiB. All this
        // takes less than 15 minutes, so none as large as that goes again. That makes about 97 pieces at worst, and
        // 33 rounds.
        val most = sizes.sumOf { (it + SMALLEST_CHUNK - 1) / SMALLEST_CHUNK }.let { (it + 2) / 3 }
        var rounds = 1L
        while (made.instance !in server.packages.records && rounds < most) sync().also { rounds++ }
        val got = server.packages.records.getValue(made.instance)
        assertEquals(xml, got.xml)
        assertEquals(listOf(sha256(photo), sha256(video)), got.files.map { sha256(it.bytes) })
        assertEquals("nothing goes twice", sizes.sum(), arrived)
        assertEquals(listOf(made.instance), server.packages.stored)
    }

    @Test
    fun `goes on from where the server says after an answer was lost`() = atWork(timeout = 2.minutes) {
        line = noNetwork
        val made = record(files = mapOf("video.mp4" to video))
        direct()
        val offsets = mutableListOf<String?>()
        between(
            at("PATCH", "/packages/") { next ->
                val unlucky = times(1, loseAnswer)(next)
                val watched: Line = { r ->
                    offsets += r.headers["Upload-Offset"]
                    unlucky(r)
                }
                watched
            }
        )
        sync()
        sync()
        assertEquals(listOf("0", "262144"), offsets.take(2))
        assertTrue(made.instance in server.packages.records)
        // The same with a wrong offset: the server forgot the pieces it had.
        val second = record(files = mapOf("video.mp4" to video))
        between(
            at("PATCH", "/packages/", times(3) { next -> { r -> next(r).also { server.packages.forgetPieces() } } })
        )
        repeat(5) { sync() }
        assertTrue(second.instance in server.packages.records)
    }

    @Test
    fun `believes only a receipt of the pinned server for exactly this package`() = atWork {
        line = noNetwork
        val made = record()
        val stranger = TestKey.make()

        fun change(what: (receipt: JsonObject) -> String): Change = at("POST", "/packages") { next ->
            { r ->
                val said = parseStrictObject(next(r).body)
                val results = said.getValue("results").jsonArray.map {
                    val receipt = it.jsonObject["receipt"].asText().orEmpty()
                    JsonObject(it.jsonObject + ("receipt" to JsonPrimitive(what(payloadOf(receipt)))))
                }
                reply(JsonObject(mapOf("results" to JsonArray(results))))
            }
        }
        val wrong: List<(JsonObject) -> String> = listOf(
            { sign(Kind.RECEIPT, it, stranger) },
            { sign(Kind.PAGE, it, server.key) },
            { sign(Kind.RECEIPT, it.with("""{"manifest":"${"a".repeat(64)}"}"""), server.key) },
            { sign(Kind.RECEIPT, it.with("""{"package":"another"}"""), server.key) },
            { sign(Kind.RECEIPT, it.with("""{"site":"another"}"""), server.key) },
            { sign(Kind.RECEIPT, it.with("""{"status":"lost"}"""), server.key) },
            { "" }
        )
        for (way in wrong) {
            direct()
            between(change(way))
            sync()
            assertEquals(1, state.unsent)
            assertEquals(Code.BAD_RECEIPT, state.error)
            assertEquals(State.WAITING to "bad_receipt", progress(made.id)?.run { this.state to reason })
            assertEquals(listOf("waiting"), states())
        }
        direct()
        sync()
        assertEquals(listOf("sent"), states())
        assertEquals(listOf(made.instance), server.packages.stored)
    }

    @Test
    fun `keeps a refused record, says why, and can send it again`() = atWork {
        server.packages.reject = { "too_large" }
        val made = record(files = mapOf("a.jpg" to "a".utf8()))
        sync()
        assertEquals(1 to 1, state.unsent to state.attention)
        assertEquals(State.ATTENTION to "too_large", progress(made.id)?.run { this.state to reason })
        assertEquals("attention" to "too_large", summary(made.id).run { this.state.name.lowercase() to reason })
        // It is final: the app does not try again by itself.
        server.log.clear()
        sync()
        pass(20 * MINUTES)
        assertEquals(0, asked("POST /packages"))
        vault.unlock(GOOD_PIN)

        server.packages.reject = { null }
        engine.retry(made.id)
        sync()
        assertEquals(1, server.packages.records.getValue(made.instance).files.size)
        assertEquals(listOf("sent"), states())
        assertEquals(2L, server.devices.values.single().seq)
    }

    @Test
    fun `shows why a record that was sent is looked at by a person`() = atWork {
        server.packages.quarantine = { "lost access" }
        val made = record()
        sync()
        assertEquals("sent" to "lost access", summary(made.id).run { this.state.name.lowercase() to reason })
    }

    @Test
    fun `sends a correction after the record that it corrects`() = atWork {
        line = noNetwork
        val first = record(files = mapOf("a.jpg" to "the photo".utf8()))
        val second = record(corrects = first.id) { "<data>better</data>" }
        val third = record(corrects = second.id) { "<data>best</data>" }
        direct()
        // The first try of the first record goes wrong; the corrections must wait for it.
        val order = mutableListOf<String?>()
        server.packages.quarantine = { m ->
            order += m["instance"].asText()
            null
        }
        between(at("POST", "/packages", times(1, always { answer(400, """{"code":"odd"}""") })))
        sync()
        sync()
        assertEquals(listOf(first, second, third).map { it.instance }, order)
        val records = server.packages.records
        assertEquals(second.instance, records.getValue(third.instance).replaces)
        assertEquals("the photo", text(records.getValue(second.instance).files.single().bytes))
    }

    private fun Field.poison(instance: String, answer: () -> Reply): Change = at("POST", "/packages") { next ->
        { r ->
            val sent = parseStrictObject(checkNotNull(r.body)).getValue("packages").jsonArray
            val names = sent.map { payloadOf(it.jsonObject["manifest"].asText().orEmpty())["instance"].asText() }
            if (instance in names) answer() else next(r)
        }
    }

    @Test
    fun `does not let one record that the server refuses to read hold up the others`() =
        holdsUpNobody("odd") { answer(400, """{"code":"odd"}""") }

    @Test
    fun `does not let one record that breaks the server hold up the others`() =
        holdsUpNobody("server_error") { answer(500, "out of order") }

    private fun holdsUpNobody(reason: String, answer: () -> Reply) = atWork {
        line = noNetwork
        val records = List(6) { record() }
        val bad = records[2]
        direct()
        between(poison(bad.instance, answer))
        // By itself, with growing waits.
        reopen(unlock = false)
        pass(12 * MINUTES)
        assertEquals(5, server.packages.records.size)
        assertEquals(1, state.unsent)
        assertEquals(reason, progress(bad.id)?.reason)
        direct()
        sync()
        assertEquals(6, server.packages.records.size)
    }

    @Test
    fun `asks first after a failure, because the answers may have arrived`() = atWork {
        line = noNetwork
        val made = record()
        direct()
        val sent = mutableListOf<Boolean>()
        between(
            at("POST", "/packages") { next ->
                { r ->
                    sent += "\"content\"" in checkNotNull(r.body).decodeToString()
                    next(r).let { if (sent.size == 1) answer(500) else it }
                }
            }
        )
        reopen(unlock = true)
        pass(10 * MINUTES)
        assertEquals(listOf(true, false), sent)
        assertTrue(made.instance in server.packages.records)
        assertEquals(0, state.unsent)
    }

    @Test
    fun `sends a record later that the server could not deal with, and the others now`() = atWork {
        line = noNetwork
        val first = record()
        val second = record()
        server.packages.fail = { m -> if (m["instance"].asText() == first.instance) "busy" else null }
        direct()
        sync()
        assertEquals(State.WAITING to "busy", progress(first.id)?.run { this.state to reason })
        assertEquals(listOf(second.instance), server.packages.stored)
        server.log.clear()
        pass(10_000)
        assertEquals(0, asked("POST /packages"))
        server.packages.fail = { null }
        pass(MINUTES)
        assertEquals(listOf(second.instance, first.instance), server.packages.stored)
        assertEquals(0 to 0, state.unsent to state.attention)
    }

    @Test
    fun `recognises a login page and does not take it for the server`() = atWork {
        line = { answer(200, "<html>Please sign in</html>") }
        val made = record()
        // Not in the middle of the check that comes every five minutes.
        pass(20 * MINUTES + 5000)
        assertEquals(Connection.OFFLINE to 1, state.connection to state.unsent)
        sync()
        assertEquals(Code.SERVER_ERROR, state.error)
        direct()
        // Failures count for ten minutes.
        pass(11 * MINUTES)
        assertTrue(made.instance in server.packages.records)
    }

    /** The contract, unlike the web app: a record of a project that the person has left waits for its return. */
    @Test
    fun `sends a record again when the person is back in the project`() = atWork({
        put("project", "project-1", json("""{"name":"Household survey"}"""))
        addForm("form-1")
    }) {
        server.packages.reject = { "not_allowed" }
        server.delete("project", "project-1")
        server.delete("form", "form-1")
        val made = record()
        sync()
        assertEquals("not_allowed", progress(made.id)?.reason)
        server.packages.reject = { null }
        sync()
        assertEquals(emptyList<String>(), server.packages.stored)
        server.put("project", "project-1", json("""{"name":"Household survey"}"""))
        server.addForm("form-1")
        sync()
        sync()
        assertEquals(listOf(made.instance), server.packages.stored)
        assertEquals(listOf("sent"), states())
    }
}
