// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.network

import io.github.obhijatra.app.sync.device.phone.HttpRequest
import java.util.concurrent.CountDownLatch
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Deferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.delay
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import kotlinx.coroutines.withTimeoutOrNull
import mockwebserver3.MockResponse
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.Timeout

private const val MIB = 1L shl 20

/** Far less than any time limit of the caller, far more than it needs. */
private const val AT_ONCE_MS = 2000L

/** What the systems on both sides may hold back for a reader that does not read. */
private const val UNDER_WAY = 48 * MIB

/** Leaving early, and bodies that are larger than what a phone can hold. */
class CuttingTest {
    @get:Rule
    val limit: Timeout = Timeout.seconds(60)

    private val http = trustingHttp()

    /** Runs [work] until [ready], cancels it, and returns what it threw. */
    private suspend fun CoroutineScope.cancelWhen(ready: Deferred<Unit>, work: suspend () -> Unit): Throwable? {
        var thrown: Throwable? = null
        val job = async(Dispatchers.Default) {
            try {
                work()
            } catch (e: Throwable) {
                thrown = e
                throw e
            }
        }
        ready.await()
        withTimeout(AT_ONCE_MS) { job.cancelAndJoin() }
        return thrown
    }

    @Test
    fun cancellingCutsTheConnectionWhileWaitingForTheHead() = runBlocking {
        SilentServer(says = "").use { server ->
            val thrown = cancelWhen(server.asked) { http.send(get(server.url)) }
            assertTrue("$thrown", thrown is CancellationException)
            withTimeout(AT_ONCE_MS) { server.gone.await() }
        }
    }

    @Test
    fun cancellingCutsTheConnectionInTheMiddleOfABody() = runBlocking {
        SilentServer(says = "HTTP/1.1 200 OK\r\nContent-Length: 1000\r\n\r\nabc").use { server ->
            val started = CompletableDeferred<Unit>()
            val thrown = cancelWhen(started) {
                http.send(get(server.url)).use { answer ->
                    assertEquals("abc", answer.read()?.decodeToString())
                    started.complete(Unit)
                    answer.read()
                }
            }
            assertTrue("$thrown", thrown is CancellationException)
            withTimeout(AT_ONCE_MS) { server.gone.await() }
        }
    }

    @Test
    fun cancellingCutsTheConnectionWhileSending() = runBlocking {
        SilentServer(says = "").use { server ->
            // More than the systems hold back, so that the client is still busy with it.
            val body = ByteArray((UNDER_WAY + 16 * MIB).toInt())
            val thrown = cancelWhen(server.asked) { http.send(HttpRequest("POST", server.url, body = body)) }
            assertTrue("$thrown", thrown is CancellationException)
            withTimeout(AT_ONCE_MS) { server.gone.await() }
        }
    }

    @Test
    fun aTimeLimitOfTheCallerEndsARequest() = runBlocking {
        SilentServer(says = "").use { server ->
            assertNull(withTimeoutOrNull(200) { http.send(get(server.url)) })
            withTimeout(AT_ONCE_MS) { server.gone.await() }
        }
    }

    @Test
    fun cancellingDoesNotWaitForTheAddressOfTheServer() = runBlocking {
        val asked = CompletableDeferred<Unit>()
        val answered = CountDownLatch(1)
        val stuck = trustingHttp {
            dns {
                asked.complete(Unit)
                answered.await()
                listOf(loopbackAddress)
            }
        }
        val thrown = cancelWhen(asked) { stuck.send(get("https://localhost:1/")) }
        assertTrue("$thrown", thrown is CancellationException)
        answered.countDown()
    }

    @Test
    fun closingEarlyLeavesTheRestWithTheServer() = runBlocking {
        secureServer().use { server ->
            val body = LongBody(256 * MIB)
            server.enqueue(MockResponse.Builder().body(body).build())
            http.send(get(server.address())).use { assertNotNull(it.read()) }
            withTimeout(AT_ONCE_MS) { body.cutOff.await() }
            assertTrue("${body.written} bytes were sent", body.written.get() < UNDER_WAY)
        }
    }

    @Test
    fun aLargeBodyWaitsForItsReader() = runBlocking {
        secureServer().use { server ->
            val body = LongBody(128 * MIB)
            server.enqueue(MockResponse.Builder().body(body).build())
            var received = 0L
            http.send(get(server.address())).use { answer ->
                while (true) {
                    val piece = answer.read() ?: break
                    assertTrue("a piece of ${piece.size} bytes", piece.size in 1..64 * 1024)
                    if (received == 0L) delay(500)
                    received += piece.size
                    val ahead = body.written.get() - received
                    assertTrue("$ahead bytes ahead of the reader", ahead < UNDER_WAY)
                }
            }
            assertEquals(128 * MIB, received)
        }
    }
}
