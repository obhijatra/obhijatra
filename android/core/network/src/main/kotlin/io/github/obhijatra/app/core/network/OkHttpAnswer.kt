// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.network

import io.github.obhijatra.app.sync.device.phone.HttpAnswer
import okhttp3.Call
import okhttp3.Headers
import okhttp3.Interceptor
import okhttp3.Response
import okio.Buffer

private const val LARGEST_PIECE = 64L * 1024

/** The headers of an answer as they came from the server; travels with the request as its tag. */
internal class Head {
    @Volatile
    var headers: Headers = Headers.headersOf()
}

/**
 * Keeps the headers and hides Retry-After from OkHttp, which would send the request again by itself after
 * "503, Retry-After: 0" and stumble over a number that does not fit into an Int.
 */
internal object HeadKeeper : Interceptor {
    override fun intercept(chain: Interceptor.Chain): Response {
        val request = chain.request()
        val response = chain.proceed(request)
        request.tag(Head::class.java)?.headers = response.headers
        return response.newBuilder().removeHeader("Retry-After").build()
    }
}

internal class OkHttpAnswer(private val call: Call, private val response: Response, private val head: Head) :
    HttpAnswer {
    private val source = response.body.source()
    private val length = response.body.contentLength()
    private var received = 0L

    /** True once the whole body is here, so that the connection can serve the next request. */
    @Volatile
    private var complete = length == 0L

    val isRedirect: Boolean get() = response.isRedirect

    override val status: Int get() = response.code

    override fun header(name: String): String? = head.headers[name]

    override suspend fun read(): ByteArray? = call.blocking {
        synchronized(source) {
            val piece = Buffer()
            val size = source.read(piece, LARGEST_PIECE)
            if (size > 0) received += size
            complete = size < 0 || received == length
            if (size < 0) null else piece.readByteArray()
        }
    }

    /** Cuts the connection when a part of the body is still to come: OkHttp would go on reading for a while. */
    override fun close() {
        if (complete) return response.close()
        call.cancel()
        // A read that was cancelled may still be on its way out.
        waitingThreads.execute { synchronized(source) { response.close() } }
    }
}
