// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.network

import java.net.InetAddress
import kotlinx.coroutines.runBlocking
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import okhttp3.tls.HandshakeCertificates
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Rule
import org.junit.Test
import org.junit.rules.Timeout

/** Whom it talks to, and over which connection. */
class ConnectionsTest {
    @get:Rule
    val limit: Timeout = Timeout.seconds(60)

    private val open = mutableListOf<AutoCloseable>()

    @After
    fun stop() = open.forEach(AutoCloseable::close)

    private fun server(certificates: HandshakeCertificates = Certificates.server()) =
        secureServer(certificates).also { server ->
            open += server
            repeat(5) { server.enqueue(MockResponse(body = "hello")) }
        }

    @Test
    fun usesAConnectionAgainOnTheSameNetworkOnly() = runBlocking {
        val server = server()
        var network = "wifi-1"
        val http = trustingHttp(networkId = { network })

        suspend fun connectionUsed(): Int {
            http.send(get(server.address())).readAll()
            return server.takeRequest().connectionIndex
        }
        val first = connectionUsed()
        assertEquals(first, connectionUsed())
        network = "mobile-2"
        val second = connectionUsed()
        assertEquals(first + 1, second)
        assertEquals(second, connectionUsed())
    }

    @Test
    fun triesTheNextAddressWhenOneDoesNotAnswer() = runBlocking {
        val server = server()
        val nobody = InetAddress.getByName("127.0.0.2")
        val http = trustingHttp { dns { listOf(nobody, loopbackAddress) } }
        assertEquals("hello", http.send(get(server.address())).readAll().decodeToString())
        assertEquals(1, server.requestCount)
    }

    @Test
    fun refusesACertificateThatTheSystemDoesNotTrust() = runBlocking {
        failsWithIOException { OkHttpHttp().send(get(server().address())) }
    }

    @Test
    fun refusesACertificateThatIsNotValidToday() = runBlocking {
        val day = Certificates::daysFromNow
        for ((from, to) in listOf(day(-30) to day(-1), day(1) to day(30))) {
            val server = server(Certificates.server(validFrom = from, validTo = to))
            failsWithIOException { trustingHttp().send(get(server.address())) }
        }
    }

    @Test
    fun refusesTheCertificateOfAnotherServer() = runBlocking {
        val server = server(Certificates.server(host = "elsewhere.example"))
        failsWithIOException { trustingHttp().send(get(server.address())) }
    }

    @Test
    fun refusesPlainHttpExceptToTheNamedHosts() = runBlocking {
        val server = MockWebServer()
        open += server
        server.start(loopbackAddress, 0)
        server.enqueue(MockResponse(body = "plain"))
        val url = "http://127.0.0.1:${server.port}/"
        failsWithIOException { OkHttpHttp().send(get(url)) }
        failsWithIOException { OkHttpHttp(setOf("localhost", "10.0.2.2")).send(get(url)) }
        assertEquals(0, server.requestCount)
        assertEquals("plain", OkHttpHttp(setOf("127.0.0.1")).send(get(url)).readAll().decodeToString())
    }

    @Test
    fun plainHttpCanOnlyBeAllowedToThisMachine() {
        for (host in listOf("192.168.0.10", "server.example")) {
            assertThrows(IllegalArgumentException::class.java) { OkHttpHttp(setOf(host)) }
        }
    }
}
