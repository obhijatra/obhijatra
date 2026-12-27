// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.phone

/** HTTPS, without anything clever: no redirects, no cookies, no cache, no repeated requests. */
interface Http {
    /**
     * Sends a request and returns when the head of the answer is here. Throws java.io.IOException when there
     * is no answer; a DeviceError with CERTIFICATE_REFUSED when somebody is there whom the phone does not take for the
     * server. Cancelling the coroutine cuts the connection.
     */
    suspend fun send(request: HttpRequest): HttpAnswer
}

class HttpRequest(
    val method: String,
    /** The whole address, https:// included. */
    val url: String,
    val headers: Map<String, String> = emptyMap(),
    val body: ByteArray? = null
)

/** An answer whose body has not been read yet. Must be closed. */
interface HttpAnswer : AutoCloseable {
    val status: Int

    /** Null when there is no such header. Upper and lower case count as the same. */
    fun header(name: String): String?

    /** The next piece of the body as it arrives, or null at its end. Throws java.io.IOException. */
    suspend fun read(): ByteArray?
}
