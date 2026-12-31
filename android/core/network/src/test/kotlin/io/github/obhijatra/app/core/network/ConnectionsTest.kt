// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.network

import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.isCode
import io.github.obhijatra.app.sync.device.phone.HttpRequest
import io.github.obhijatra.app.sync.device.phone.OfficeAuthorities
import java.io.IOException
import java.net.InetAddress
import java.net.Proxy
import java.net.ServerSocket
import kotlin.concurrent.thread
import kotlinx.coroutines.runBlocking
import mockwebserver3.MockResponse
import mockwebserver3.MockWebServer
import okhttp3.OkHttpClient
import okhttp3.tls.HandshakeCertificates
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Rule
import org.junit.Test
import org.junit.rules.Timeout

/** A name on the internet. The tests lead it to this machine. */
private const val OUTSIDE = "survey.example.org"

/** Whom it talks to, and over which connection. See OfficeCertificateCases for servers inside an office. */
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

    /** Every name leads to this machine, and none to a proxy that this machine may use for others. */
    private fun OkHttpClient.Builder.leadHere() {
        dns { listOf(loopbackAddress) }
        proxy(Proxy.NO_PROXY)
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

    /** Outside an office nothing but the system's check counts, whatever a site has named. */
    @Test
    fun refusesACertificateThatTheSystemDoesNotTrust() = runBlocking {
        val server = server(Certificates.server(host = OUTSIDE))
        val url = "https://$OUTSIDE:${server.port}/"
        val http = OkHttpHttp(emptySet(), { "" }) { leadHere() }
        refusesCertificate { http.send(get(url)) }
        val named = OfficeAuthorities("site", listOf(Certificates.listed))
        refusesCertificate { http.send(HttpRequest("GET", url, office = named)) }
        failsWithIOException { http.askUnchecked(url) }
        assertEquals(0, server.requestCount)
        // The same authority, once the system trusts it.
        val trusting = trustingHttp { leadHere() }
        assertEquals("hello", trusting.send(get(url)).readAll().decodeToString())
    }

    /** Inside an office it says something else, because the site itself may vouch for its server there. */
    @Test
    fun refusesACertificateInsideAnOfficeForWhichNobodyVouches() = runBlocking {
        refusesCertificate(Code.CERTIFICATE_UNKNOWN) { OkHttpHttp().send(get(server().address())) }
    }

    @Test
    fun refusesACertificateThatIsNotValidToday() = runBlocking {
        val day = Certificates::daysFromNow
        for (host in listOf("localhost", OUTSIDE)) {
            for ((from, to) in listOf(day(-30) to day(-1), day(1) to day(30))) {
                val server = server(Certificates.server(host, validFrom = from, validTo = to))
                val http = trustingHttp { leadHere() }
                refusesCertificate { http.send(get("https://$host:${server.port}/")) }
            }
        }
    }

    @Test
    fun refusesTheCertificateOfAnotherServer() = runBlocking {
        val server = server(Certificates.server(host = "elsewhere.example"))
        for (host in listOf("localhost", OUTSIDE)) {
            val http = trustingHttp { leadHere() }
            refusesCertificate { http.send(get("https://$host:${server.port}/")) }
        }
    }

    /** As with a server that has an address of IPv6 too, on a network without it. */
    @Test
    fun refusesACertificateAlsoWhenAnotherAddressDoesNotAnswer() = runBlocking {
        val nobody = InetAddress.getByName("127.0.0.2")
        for (addresses in listOf(listOf(nobody, loopbackAddress), listOf(loopbackAddress, nobody))) {
            val server = server(Certificates.server(host = "elsewhere.example"))
            refusesCertificate { trustingHttp { dns { addresses } }.send(get(server.address())) }
        }
    }

    /** The person is told to look at the date of the phone, so a line that breaks must not end there. */
    @Test
    fun aHandshakeThatBreaksOffSaysNothingAboutTheCertificate() = runBlocking {
        val server = ServerSocket(0, 1, loopbackAddress).also { open += it }
        thread(isDaemon = true) { server.accept().use { it.getInputStream().read() } }
        val error = assertThrows(IOException::class.java) {
            runBlocking { trustingHttp().send(get("https://localhost:${server.localPort}/")) }
        }
        assertFalse("$error", error.isCode(Code.CERTIFICATE_REFUSED, Code.CERTIFICATE_UNKNOWN))
    }

    /** It has an error of its own: only here the date of the phone or the authority can be the reason. */
    private suspend fun refusesCertificate(code: Code = Code.CERTIFICATE_REFUSED, work: suspend () -> Unit) = try {
        work()
        fail("The certificate was accepted")
    } catch (e: IOException) {
        assertTrue("$e", e.isCode(code))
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
