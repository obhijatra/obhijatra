// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.network

import io.github.obhijatra.app.sync.device.phone.isInsideOffice
import java.io.IOException
import java.security.cert.X509Certificate
import java.util.concurrent.TimeUnit
import javax.net.ssl.SSLContext
import javax.net.ssl.X509TrustManager
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.ConnectionPool
import okhttp3.ConnectionSpec
import okhttp3.Dns
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrlOrNull
import okhttp3.Interceptor
import okhttp3.OkHttpClient
import okhttp3.Protocol
import okhttp3.Request
import okhttp3.Response

private const val MOST_BYTES = 64L * 1024

/** Of everything that comes in: the description, and what HTTP says around it and in between. */
private const val MOST_IN_ALL = 2 * MOST_BYTES

/** For all of it, from looking up the address to the last byte. */
private const val MOST_MS = 20_000L

/**
 * **The only place in this app that does not check who answers.** A server inside an office may have made its
 * certificate itself, and the way to learn of its authority is to ask the server (contracts/osp-v1.md, "A server with
 * a certificate of its own"). What comes back proves itself by the signature in it, and is worth nothing without.
 *
 * So that this can never serve anything else:
 * - it takes an address, asks for one fixed path there and gives bytes: no caller can add a header, a body or a code,
 *   and none gets hold of the client, the connection or the class that accepts every certificate;
 * - it asks only inside an office. Everybody else can have a real certificate;
 * - TLS, connection and cache of sessions are made for one question and thrown away. A session from here that went on
 *   elsewhere would show no certificate any more, so nothing would be checked;
 * - it follows nobody, repeats nothing, unpacks nothing, reads 64 KiB at most and ends after 20 seconds.
 *
 * What the other side learns: that somebody at this address of the network asks for a description.
 */
internal class UncheckedSite(private val dns: Dns, private val mostMs: Long = MOST_MS) {
    suspend fun ask(origin: String): ByteArray {
        val address = origin.toHttpUrlOrNull()?.takeIf { it.isHttps && isInsideOffice(it.host) }
            ?: throw IOException("Not an address inside an office")
        val client = withContext(Dispatchers.IO) { clientForOneQuestion() }
        val call = client.newCall(question(address))
        try {
            return call.blocking { call.execute().use(::read) }
        } finally {
            client.connectionPool.evictAll()
        }
    }

    private fun question(address: HttpUrl) = Request.Builder()
        .url(
            HttpUrl.Builder().scheme("https").host(address.host).port(address.port).encodedPath("/osp/v1/site").build()
        )
        .header("Connection", "close")
        // Otherwise OkHttp asks for gzip and unpacks it.
        .header("Accept-Encoding", "identity")
        .build()

    private fun read(answer: Response): ByteArray {
        val body = answer.body.source()
        // Asks for one byte too many, whatever the other side says about the length.
        if (body.request(MOST_BYTES + 1)) throw IOException("The description is too long")
        return body.readByteArray()
    }

    private fun clientForOneQuestion(): OkHttpClient {
        val tls = SSLContext.getInstance("TLS").apply { init(null, arrayOf(Anybody), null) }
        return OkHttpClient.Builder()
            .sslSocketFactory(LimitedTls(tls.socketFactory, MOST_IN_ALL), Anybody)
            .hostnameVerifier { _, _ -> true }
            .connectionPool(ConnectionPool(0, 1, TimeUnit.SECONDS))
            .dns(dns)
            .protocols(listOf(Protocol.HTTP_1_1))
            .connectionSpecs(listOf(ConnectionSpec.MODERN_TLS))
            .retryOnConnectionFailure(false)
            .followRedirects(false)
            .followSslRedirects(false)
            .callTimeout(mostMs, TimeUnit.MILLISECONDS)
            .addNetworkInterceptor(OnlyADescription)
            .build()
    }

    /** Ends everything but a plain answer before OkHttp itself could follow it or ask a second time. */
    private object OnlyADescription : Interceptor {
        override fun intercept(chain: Interceptor.Chain): Response {
            val answer = chain.proceed(chain.request())
            val packing = answer.header("Content-Encoding") ?: "identity"
            if (answer.code == 200 && packing.equals("identity", ignoreCase = true)) return answer
            answer.close()
            throw IOException("This is no description")
        }
    }

    /** Accepts every certificate. Private to this class, which gives out nothing but the bytes of one answer. */
    @Suppress("CustomX509TrustManager", "TrustAllX509TrustManager")
    private object Anybody : X509TrustManager {
        override fun checkServerTrusted(chain: Array<X509Certificate>, authType: String) = Unit

        override fun checkClientTrusted(chain: Array<X509Certificate>, authType: String) = Unit

        override fun getAcceptedIssuers(): Array<X509Certificate> = emptyArray()
    }
}
