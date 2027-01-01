// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.network

import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.deviceCode
import io.github.obhijatra.app.sync.device.phone.HttpRequest
import java.io.ByteArrayOutputStream
import java.io.IOException
import java.io.OutputStream
import java.util.concurrent.atomic.AtomicBoolean
import java.util.zip.GZIPOutputStream
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.Timeout

private const val KIB = 1024

/**
 * The one question that goes to somebody whose certificate nobody has checked. He may be anybody, so he learns
 * nothing but that somebody asks, and his answer can do nothing but be wrong. Run on a computer and on real Android.
 */
abstract class UncheckedQuestionCases {
    @get:Rule
    val limit: Timeout = Timeout.seconds(120)

    private val open = mutableListOf<AutoCloseable>()
    private val http = OkHttpHttp()

    @After
    fun stop() = open.forEach(AutoCloseable::close)

    private fun server(answer: OutputStream.(String) -> Unit) =
        OfficeServer(MadeUpOffice().chain, answer = answer).also { open += it }

    private fun ask(server: OfficeServer): ByteArray = runBlocking { http.askUnchecked(server.url) }

    private fun getsNothing(answer: OutputStream.(String) -> Unit) {
        val server = server(answer)
        assertThrows(IOException::class.java) { ask(server) }
        // Once: it does not try again, and follows nobody anywhere.
        assertEquals(1, server.heard.size)
    }

    private fun OutputStream.say(text: String) = write(text.encodeToByteArray())

    @Test
    fun saysNothingAboutWhoAsks() {
        val server = server(answering("anything"))
        assertEquals("anything", ask(server).decodeToString())
        val lines = server.heard.single().second.trim().lines()
        assertEquals("GET /osp/v1/site HTTP/1.1", lines.first())
        val headers = lines.drop(1).associate { it.substringBefore(": ").lowercase() to it.substringAfter(": ") }
        val expected =
            mapOf("host" to "localhost:${server.port}", "connection" to "close", "accept-encoding" to "identity")
        assertEquals(expected, headers - "user-agent")
        assertTrue(headers["user-agent"], headers["user-agent"].orEmpty().matches(Regex("okhttp/[0-9.]+")))
    }

    @Test
    fun usesNothingOfThatConnectionAgain() {
        val server = server(answering("anything"))
        ask(server)
        ask(server)
        // Two questions, two connections. And an ordinary request is refused as before: no session goes on.
        assertEquals(listOf(0, 1), server.heard.map { it.first })
        val refused = assertThrows(IOException::class.java) {
            runBlocking { http.send(HttpRequest("GET", server.url)) }
        }
        assertEquals(Code.CERTIFICATE_UNKNOWN, refused.deviceCode)
        assertEquals(2, server.heard.size)
    }

    @Test
    fun readsNoMoreThan64Kibibytes() {
        val most = ByteArray(64 * KIB) { 'x'.code.toByte() }
        val more = most + most[0]

        fun withLength(body: ByteArray): OutputStream.(String) -> Unit = {
            say("HTTP/1.1 200 OK\r\nContent-Length: ${body.size}\r\n\r\n")
            write(body)
        }

        fun withoutLength(body: ByteArray): OutputStream.(String) -> Unit = {
            say("HTTP/1.1 200 OK\r\n\r\n")
            write(body)
            flush()
            throw IOException("this is the end")
        }

        fun inPieces(body: ByteArray): OutputStream.(String) -> Unit = {
            say("HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n")
            for (piece in body.asList().chunked(10_000)) {
                say("${piece.size.toString(16)}\r\n")
                write(piece.toByteArray())
                say("\r\n")
            }
            say("0\r\n\r\n")
        }
        for (way in listOf(::withLength, ::withoutLength, ::inPieces)) {
            assertArrayEquals(most, ask(server(way(most))))
            getsNothing(way(more))
        }
    }

    @Test
    fun isNotKeptByAnAnswerWithoutEnd() {
        val piece = ByteArray(16 * KIB)
        getsNothing {
            say("HTTP/1.1 200 OK\r\n\r\n")
            while (true) write(piece)
        }
        getsNothing {
            say("HTTP/1.1 200 OK\r\n")
            while (true) say("X-More: and more\r\n")
        }
    }

    /**
     * In an answer that comes in pieces a line says how long the next one is. OkHttp itself would read that line to
     * its end, wherever that is, and keep all of it in memory.
     */
    @Test
    fun isNotKeptByAPieceWhoseLengthNeverEnds() {
        val zeros = ByteArray(64 * KIB) { '0'.code.toByte() }
        for (before in listOf("1;", "1\r\nx", "")) {
            val isAllRead = AtomicBoolean()
            getsNothing {
                say("HTTP/1.1 200 OK\r\nTransfer-Encoding: chunked\r\n\r\n$before")
                repeat(32 * KIB / 64) { write(zeros) }
                isAllRead.set(true)
            }
            assertFalse("32 MiB were read after \"$before\"", isAllRead.get())
        }
    }

    /** What is packed small can be very large, so nothing packed is taken at all. */
    @Test
    fun unpacksNothing() {
        val packed = ByteArrayOutputStream().also { all ->
            GZIPOutputStream(all).use { it.write(ByteArray(10_000 * KIB)) }
        }.toByteArray()
        assertTrue(packed.size < 64 * KIB)
        getsNothing {
            say("HTTP/1.1 200 OK\r\nContent-Encoding: gzip\r\nContent-Length: ${packed.size}\r\n\r\n")
            write(packed)
        }
    }

    @Test
    fun goesNowhereElse() {
        val other = server(answering("somewhere else"))
        for (status in listOf(301, 302, 307, 308)) {
            getsNothing { say("HTTP/1.1 $status Moved\r\nLocation: ${other.url}/\r\nContent-Length: 0\r\n\r\n") }
        }
        assertEquals(emptyList<Any>(), other.heard)
        // OkHttp itself would ask again at once.
        getsNothing { say("HTTP/1.1 503 Busy\r\nRetry-After: 0\r\nContent-Length: 0\r\n\r\n") }
        getsNothing { say("HTTP/1.1 401 Who\r\nWWW-Authenticate: Basic realm=\"x\"\r\nContent-Length: 0\r\n\r\n") }
        getsNothing { say("HTTP/1.1 404 Not Found\r\nContent-Length: 2\r\n\r\n{}") }
        getsNothing { say("nonsense\r\n\r\n") }
    }

    /** A public address can have a real certificate, so nobody without one is asked anything there. */
    @Test
    fun asksOnlyInsideAnOffice() {
        for (url in listOf(
            "https://example.org",
            "https://8.8.8.8",
            "https://[2001:db8::1]",
            "https://lan.example.org",
            "http://192.168.1.10",
            "http://localhost",
            "192.168.1.10",
            "nonsense",
            ""
        )) {
            val refused = assertThrows(IOException::class.java) { runBlocking { http.askUnchecked(url) } }
            assertEquals("$url: $refused", "Not an address inside an office", refused.message)
        }
    }

    /** Nobody who shows the certificate of another server would be believed afterwards, whatever he says here. */
    @Test
    fun asksNobodyWhoseCertificateIsForAnotherName() {
        val elsewhere = MadeUpOffice(hosts = listOf("elsewhere.lan", "127.0.0.1"))
        val server = OfficeServer(elsewhere.chain, answer = answering("anything")).also { open += it }
        assertThrows(IOException::class.java) { ask(server) }
        assertEquals(emptyList<Any>(), server.heard)
        // Its address is one that the certificate names.
        val byAddress = runBlocking { http.askUnchecked("https://127.0.0.1:${server.port}") }
        assertEquals("anything", byAddress.decodeToString())
    }

    /** Whatever stands behind the name of the server in the address: there is only this one question. */
    @Test
    fun asksForNothingElse() {
        val server = server(answering("anything"))
        runBlocking { http.askUnchecked("https://me:secret@localhost:${server.port}/collect/?code=1#e=2") }
        val head = server.heard.single().second
        assertTrue(head, head.startsWith("GET /osp/v1/site HTTP/1.1\r\n"))
        for (word in listOf("secret", "code", "collect", "me:")) assertTrue(head, word !in head)
    }
}
