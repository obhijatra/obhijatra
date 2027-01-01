// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.network

import io.github.obhijatra.app.sync.device.phone.HttpAnswer
import io.github.obhijatra.app.sync.device.phone.HttpRequest
import java.io.IOException
import java.net.InetAddress
import java.net.Socket
import java.util.Base64
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicLong
import kotlin.concurrent.thread
import kotlinx.coroutines.CompletableDeferred
import mockwebserver3.MockResponseBody
import mockwebserver3.MockWebServer
import okhttp3.OkHttpClient
import okhttp3.tls.HandshakeCertificates
import okhttp3.tls.HeldCertificate
import okio.Buffer
import okio.BufferedSink
import org.junit.Assert.fail

internal val loopbackAddress: InetAddress = InetAddress.getByName("127.0.0.1")

/** An invented certificate authority and what it signs. */
internal object Certificates {
    private val root = HeldCertificate.Builder().certificateAuthority(0).commonName("Test root").build()

    /** The certificate of a server that calls itself [host]. */
    fun server(host: String = "localhost", validFrom: Long = daysFromNow(-1), validTo: Long = daysFromNow(1)) =
        HandshakeCertificates.Builder().heldCertificate(
            HeldCertificate.Builder()
                .signedBy(root)
                .addSubjectAlternativeName(host)
                .validityInterval(validFrom, validTo)
                .build()
        ).build()

    /** The authority as a site would name it. */
    val listed: String = Base64.getUrlEncoder().withoutPadding().encodeToString(root.certificate.encoded)

    fun daysFromNow(days: Long) = System.currentTimeMillis() + TimeUnit.DAYS.toMillis(days)

    private val trusting = HandshakeCertificates.Builder().addTrustedCertificate(root.certificate).build()

    /** Makes a client trust the invented authority. */
    fun trust(client: OkHttpClient.Builder) {
        client.sslSocketFactory(trusting.sslSocketFactory(), trusting.trustManager)
    }
}

internal fun secureServer(certificates: HandshakeCertificates = Certificates.server()) = MockWebServer().apply {
    useHttps(certificates.sslSocketFactory())
    start(loopbackAddress, 0)
}

/** The class as in the app, except that it also trusts the invented authority. */
internal fun trustingHttp(networkId: () -> String = { "" }, adjust: OkHttpClient.Builder.() -> Unit = {}) =
    OkHttpHttp(emptySet(), networkId) {
        Certificates.trust(this)
        adjust()
    }

internal fun MockWebServer.address(path: String = "/") = "https://localhost:$port$path"

internal fun get(url: String, headers: Map<String, String> = emptyMap()) = HttpRequest("GET", url, headers)

internal suspend fun HttpAnswer.readAll(): ByteArray = use {
    val all = Buffer()
    while (true) all.write(read() ?: break)
    all.readByteArray()
}

internal inline fun failsWithIOException(work: () -> Unit) {
    try {
        work()
    } catch (_: IOException) {
        return
    }
    fail("expected an IOException")
}

/** A body that is made while it is sent, and that counts how much of it has left. */
internal class LongBody(override val contentLength: Long) : MockResponseBody {
    val written = AtomicLong()

    /** Completed when the client hung up before the end. */
    val cutOff = CompletableDeferred<Unit>()

    override fun writeTo(sink: BufferedSink) {
        val piece = ByteArray(16 * 1024)
        try {
            while (written.get() < contentLength) {
                sink.write(piece).flush()
                written.addAndGet(piece.size.toLong())
            }
        } catch (e: IOException) {
            cutOff.complete(Unit)
            throw e
        }
    }
}

/** Answers the first request with [says], word for word, then falls silent and waits for the client to go. */
internal class SilentServer(private val says: String) : AutoCloseable {
    private val listening =
        Certificates.server().sslContext().serverSocketFactory.createServerSocket(0, 1, loopbackAddress)
    val url = "https://localhost:${listening.localPort}/"

    val asked = CompletableDeferred<Unit>()
    val gone = CompletableDeferred<Unit>()

    init {
        thread(isDaemon = true) {
            try {
                listening.accept().use(::serve)
            } catch (_: IOException) {
                // The test is over, or the client left without a word.
            }
            gone.complete(Unit)
        }
    }

    private fun serve(client: Socket) {
        val lines = client.getInputStream().bufferedReader()
        do {
            val line = lines.readLine()
        } while (!line.isNullOrEmpty())
        client.getOutputStream().write(says.toByteArray())
        asked.complete(Unit)
        do {
            val next = lines.read()
        } while (next >= 0)
    }

    override fun close() = listening.close()
}
