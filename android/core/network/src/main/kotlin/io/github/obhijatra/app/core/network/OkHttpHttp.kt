// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.network

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.ErrorFacts
import io.github.obhijatra.app.sync.device.phone.Http
import io.github.obhijatra.app.sync.device.phone.HttpAnswer
import io.github.obhijatra.app.sync.device.phone.HttpRequest
import java.io.IOException
import java.security.cert.CertificateException
import java.util.concurrent.TimeUnit
import javax.net.ssl.SSLPeerUnverifiedException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.ConnectionPool
import okhttp3.ConnectionSpec
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.OkHttpClient
import okhttp3.Protocol
import okhttp3.Request

private const val CONNECT_SECONDS = 15L

/** Shorter than servers and mobile networks keep a silent connection, so that a dead one is not used again. */
private const val KEEP_SECONDS = 30L
private const val KEPT_CONNECTIONS = 2

private val loopback = setOf("localhost", "127.0.0.1", "::1", "10.0.2.2")

/**
 * HTTPS with the certificates that the system trusts. A request goes out once or fails; only connecting
 * has a time limit here, because the caller knows best how long the rest may take.
 *
 * A redirect counts as no answer, as in the web app: the server never sends one, so it comes from a login
 * page or a proxy on the way.
 */
class OkHttpHttp internal constructor(
    private val plainHttpHosts: Set<String>,
    private val networkId: () -> String,
    private val adjust: OkHttpClient.Builder.() -> Unit
) : Http {
    /**
     * [plainHttpHosts] may be reached without encryption: only this machine under one of its names, for
     * tests and debug builds (10.0.2.2 is the computer that an emulator runs on).
     *
     * [networkId] names the network that the phone is on (NetworkFacts.id). Connections made on one network
     * are not used again on another, where they would hang or fail.
     */
    constructor(plainHttpHosts: Set<String> = emptySet(), networkId: () -> String = { "" }) :
        this(plainHttpHosts, networkId, {})

    init {
        require(loopback.containsAll(plainHttpHosts)) { "Plain HTTP is only for this machine" }
    }

    private var client: OkHttpClient? = null
    private var clientNetwork = ""

    override suspend fun send(request: HttpRequest): HttpAnswer {
        val head = Head()
        val prepared = prepare(request, head)
        // Reading the system's certificates takes a while the first time.
        val call = withContext(Dispatchers.IO) { clientHere() }.newCall(prepared)
        val answer = try {
            call.blocking(late = HttpAnswer::close) { OkHttpAnswer(call, call.execute(), head) }
        } catch (e: IOException) {
            throw if (isAboutCertificate(e)) DeviceError(Code.CERTIFICATE_REFUSED, ErrorFacts(status = 0), e) else e
        }
        if (answer.isRedirect) {
            answer.close()
            throw IOException("The answer was a redirect")
        }
        return answer
    }

    private fun prepare(request: HttpRequest, head: Head): Request {
        val address = request.url.toHttpUrlOrNull()
        if (address == null || !mayGoTo(address)) throw IOException("Not an HTTPS address")
        return try {
            Request.Builder().url(address).tag(Head::class.java, head).apply {
                for ((name, value) in request.headers) header(name, value)
                // Otherwise OkHttp asks for gzip and unpacks it, and sizes and hashes are not of what was sent.
                header("Accept-Encoding", "identity")
                method(request.method, bodyOf(request))
            }.build()
        } catch (_: IllegalArgumentException) {
            // OkHttp's own message can contain the value of a header, so it goes no further.
            throw IOException("This request cannot be sent")
        }
    }

    private fun mayGoTo(address: HttpUrl) = address.isHttps || address.host in plainHttpHosts

    @Synchronized
    private fun clientHere(): OkHttpClient {
        val here = networkId()
        val known = client
        if (known != null && here == clientNetwork) return known
        known?.connectionPool?.evictAll()
        val pool = ConnectionPool(KEPT_CONNECTIONS, KEEP_SECONDS, TimeUnit.SECONDS)
        val next = (known?.newBuilder() ?: firstBuilder()).connectionPool(pool).build()
        client = next
        clientNetwork = here
        return next
    }

    private fun firstBuilder() = OkHttpClient.Builder()
        // With HTTP/2 up to 16 MiB of a body would pile up in memory before anyone reads it, and be paid
        // for when nobody wants it any more. HTTP/1.1 lets the server wait, and closing it ends everything.
        .protocols(listOf(Protocol.HTTP_1_1))
        .connectionSpecs(connectionSpecs())
        .retryOnConnectionFailure(false)
        .followRedirects(false)
        .followSslRedirects(false)
        .connectTimeout(CONNECT_SECONDS, TimeUnit.SECONDS)
        .readTimeout(0, TimeUnit.SECONDS)
        .writeTimeout(0, TimeUnit.SECONDS)
        .addNetworkInterceptor(HeadKeeper)
        .apply(adjust)

    /**
     * Not every fault of TLS: a line that breaks during the handshake ends in an SSLException too. Only a certificate
     * that was looked at and refused shows that somebody answers and that the date or the authority may be wrong.
     *
     * A server can have several addresses, such as one of IPv6 that nobody reaches from here. OkHttp tries them all,
     * throws the fault of the first and keeps the others in it.
     */
    private fun isAboutCertificate(e: IOException): Boolean {
        val seen = mutableSetOf<Throwable>()
        val left = ArrayDeque<Throwable>(listOf(e))
        while (left.isNotEmpty()) {
            val fault = left.removeFirst()
            if (fault is CertificateException || fault is SSLPeerUnverifiedException) return true
            if (seen.add(fault)) left += listOfNotNull(fault.cause) + fault.suppressed
        }
        return false
    }

    /** MODERN_TLS is TLS 1.2 and 1.3. */
    private fun connectionSpecs() = buildList {
        add(ConnectionSpec.MODERN_TLS)
        if (plainHttpHosts.isNotEmpty()) add(ConnectionSpec.CLEARTEXT)
    }
}
