// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.network

import io.github.obhijatra.app.sync.device.phone.HttpRequest
import java.io.IOException
import kotlin.random.Random
import kotlinx.coroutines.runBlocking
import mockwebserver3.MockResponse
import mockwebserver3.SocketEffect
import okio.Buffer
import okio.GzipSink
import okio.buffer
import org.junit.After
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.Timeout

/** What goes out and what comes back. */
class OkHttpHttpTest {
    @get:Rule
    val limit: Timeout = Timeout.seconds(60)

    private val server = secureServer()
    private val http = trustingHttp()

    @After
    fun stop() = server.close()

    @Test
    fun sendsTheRequestAsItIs() = runBlocking {
        server.enqueue(MockResponse(code = 201))
        val body = Random(1).nextBytes(300_000)
        val path = "/osp/v1/packages?cursor=a-_%2B%2f~.&limit=100"
        val headers = mapOf("Content-Type" to "application/octet-stream", "Obhijatra-Request" to "a.b.c")
        http.send(HttpRequest("PATCH", server.address(path), headers, body)).use { assertEquals(201, it.status) }

        val seen = server.takeRequest()
        assertEquals("PATCH", seen.method)
        assertEquals(path, seen.target)
        assertEquals("application/octet-stream", seen.headers["Content-Type"])
        assertEquals("a.b.c", seen.headers["Obhijatra-Request"])
        assertEquals("300000", seen.headers["Content-Length"])
        assertArrayEquals(body, seen.body?.toByteArray())
    }

    @Test
    fun aRequestWithoutBodySaysNothingAboutOne() = runBlocking {
        server.enqueue(MockResponse())
        server.enqueue(MockResponse())
        http.send(get(server.address())).close()
        http.send(HttpRequest("POST", server.address())).close()

        assertNull(server.takeRequest().headers["Content-Length"])
        val post = server.takeRequest()
        assertEquals("0", post.headers["Content-Length"])
        assertNull(post.headers["Content-Type"])
    }

    @Test
    fun findsHeadersInAnyCase() = runBlocking {
        server.enqueue(MockResponse.Builder().addHeader("Obhijatra-Nonce", "n1").build())
        http.send(get(server.address())).use {
            assertEquals("n1", it.header("Obhijatra-Nonce"))
            assertEquals("n1", it.header("obhijatra-NONCE"))
            assertNull(it.header("Obhijatra-Page"))
        }
    }

    @Test
    fun givesTheBodyExactlyAsItCame() = runBlocking {
        val packed = Buffer().also { out -> GzipSink(out).buffer().use { it.writeUtf8("{}") } }.readByteString()
        server.enqueue(
            MockResponse.Builder().addHeader("Content-Encoding", "gzip").body(Buffer().write(packed)).build()
        )
        val answer = http.send(get(server.address(), mapOf("accept-encoding" to "gzip")))
        assertEquals("gzip", answer.header("Content-Encoding"))
        assertArrayEquals(packed.toByteArray(), answer.readAll())
        assertEquals(listOf("identity"), server.takeRequest().headers.values("Accept-Encoding"))
    }

    @Test
    fun readsABodyWhoseLengthIsNotToldBefore() = runBlocking {
        server.enqueue(MockResponse.Builder().chunkedBody("x".repeat(100_000), 7000).build())
        val answer = http.send(get(server.address()))
        assertEquals(100_000, answer.readAll().size)
        failsWithIOException { answer.read() }
    }

    @Test
    fun anErrorIsAnAnswerToo() = runBlocking {
        server.enqueue(MockResponse(code = 401, body = """{"code":"unknown_device"}"""))
        val answer = http.send(get(server.address()))
        assertEquals(401, answer.status)
        assertEquals("""{"code":"unknown_device"}""", answer.readAll().decodeToString())
    }

    @Test
    fun aRedirectIsNotAnAnswerAndNotFollowed() = runBlocking {
        for (status in listOf(301, 302, 303, 307, 308)) {
            server.enqueue(
                MockResponse.Builder().code(status).addHeader("Location", server.address("/login")).build()
            )
            failsWithIOException { http.send(get(server.address("/osp/v1/hello"))) }
            assertEquals("/osp/v1/hello", server.takeRequest().target)
        }
        assertEquals(5, server.requestCount)
    }

    @Test
    fun aBusyServerIsAskedOnlyOnce() = runBlocking {
        for (status in listOf(408, 429, 503)) {
            for (wait in listOf("0", "30", "99999999999999999999", "Sat, 26 Dec 2026 10:00:00 GMT")) {
                server.enqueue(MockResponse.Builder().code(status).addHeader("Retry-After", wait).build())
                http.send(get(server.address())).use {
                    assertEquals(status, it.status)
                    assertEquals(wait, it.header("retry-after"))
                }
            }
        }
        assertEquals(12, server.requestCount)
    }

    @Test
    fun aDroppedConnectionIsNotTriedAgain() = runBlocking {
        server.enqueue(MockResponse(body = "first"))
        server.enqueue(MockResponse.Builder().onResponseStart(SocketEffect.CloseSocket()).build())
        server.enqueue(MockResponse.Builder().onRequestStart(SocketEffect.CloseSocket()).build())
        server.enqueue(MockResponse(body = "last"))

        assertEquals("first", http.send(get(server.address())).readAll().decodeToString())
        // On the connection that has worked before, and on a new one.
        failsWithIOException { http.send(get(server.address())) }
        failsWithIOException { http.send(HttpRequest("POST", server.address(), body = byteArrayOf(1))) }
        assertEquals(3, server.requestCount)
        assertEquals("last", http.send(get(server.address())).readAll().decodeToString())
    }

    @Test
    fun aBodyThatStopsHalfwayIsAnError() = runBlocking {
        val body = Buffer().write(ByteArray(1_000_000))
        val whole = MockResponse.Builder().onResponseBody(SocketEffect.CloseSocket())
        val answers = listOf(whole.clone().body(body.clone()).build(), whole.clone().chunkedBody(body, 5000).build())
        for (response in answers) {
            server.enqueue(response)
            var received = 0
            http.send(get(server.address())).use { answer ->
                failsWithIOException {
                    while (true) received += answer.read()?.size ?: break
                }
            }
            assertTrue("got $received bytes", received in 0 until 1_000_000)
        }
        assertEquals(2, server.requestCount)
    }

    @Test
    fun remembersNeitherCookiesNorAnswers() = runBlocking {
        val response = MockResponse.Builder()
            .addHeader("Set-Cookie", "a=b; Max-Age=1000")
            .addHeader("Cache-Control", "max-age=1000")
            .build()
        repeat(2) {
            server.enqueue(response)
            http.send(get(server.address())).close()
            assertNull(server.takeRequest().headers["Cookie"])
        }
        assertEquals(2, server.requestCount)
    }

    @Test
    fun onlyIOExceptionsComeOut() = runBlocking {
        val url = server.address()
        val impossible = listOf(
            get(""),
            get("localhost"),
            get("https://"),
            get("https://two words/"),
            get("ftp://localhost/"),
            get(url, mapOf("Obhijatra-Request" to "a\r\nHost: elsewhere")),
            get(url, mapOf("Two words" to "a")),
            HttpRequest("GET", url, body = byteArrayOf(1)),
            HttpRequest("", url)
        )
        for (request in impossible) failsWithIOException { http.send(request) }
        // Android does this when an app may not use the network.
        val forbidden = trustingHttp { dns { throw SecurityException("not allowed") } }
        failsWithIOException { forbidden.send(get(url)) }
        assertEquals(0, server.requestCount)
    }

    @Test
    fun anErrorNeverRepeatsWhatTheHeadersSay() = runBlocking {
        val request = get(server.address(), mapOf("Obhijatra-Request" to "secret\u0000"))
        val error = runCatching { http.send(request) }.exceptionOrNull()
        assertTrue("$error", error is IOException)
        assertFalse("secret" in error!!.stackTraceToString())
    }
}
