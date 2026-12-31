// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.phone

import java.io.IOException

/** HTTPS, without anything clever: no redirects, no cookies, no cache, no repeated requests. */
interface Http {
    /**
     * Sends a request and returns when the head of the answer is here. Throws java.io.IOException when there
     * is no answer. When somebody is there whom the phone does not take for the server, that is a DeviceError:
     * CERTIFICATE_UNKNOWN at an address inside an office whose certificate comes from an authority that neither the
     * system nor the site vouches for, and CERTIFICATE_REFUSED for everything else, such as another name or a date.
     * Cancelling the coroutine cuts the connection.
     */
    suspend fun send(request: HttpRequest): HttpAnswer

    /**
     * Asks whoever answers at [origin], such as https://192.168.1.10, for the description of the site, and gives what
     * he said. **Nobody has checked who that is**: it counts for nothing until the signature in it has been checked
     * (contracts/osp-v1.md, "A server with a certificate of its own"). He learns only that somebody asks.
     *
     * Only for an address inside an office, and only after [send] has thrown CERTIFICATE_UNKNOWN there. Throws
     * java.io.IOException for everything that is not a short and simple answer.
     */
    suspend fun askUnchecked(origin: String): ByteArray = throw IOException("This connection checks everybody")
}

/**
 * The authorities that a [site] has named for its own server, each a certificate (base64url of DER). They count for
 * this site alone, and only inside an office: requests with others never share a connection with these.
 */
data class OfficeAuthorities(
    /** The key that vouches for them, by its fingerprint, and never an address: many offices have the same one. */
    val site: String,
    val certificates: List<String>
) {
    companion object {
        /** So many count, the first ones. */
        const val MOST = 4

        /** For a server that has not said who it is yet. */
        val NONE = OfficeAuthorities("", emptyList())
    }
}

class HttpRequest(
    val method: String,
    /** The whole address, https:// included. */
    val url: String,
    val headers: Map<String, String> = emptyMap(),
    val body: ByteArray? = null,
    val office: OfficeAuthorities = OfficeAuthorities.NONE
)

/** An answer whose body has not been read yet. Must be closed. */
interface HttpAnswer : AutoCloseable {
    val status: Int

    /** Null when there is no such header. Upper and lower case count as the same. */
    fun header(name: String): String?

    /** The next piece of the body as it arrives, or null at its end. Throws java.io.IOException. */
    suspend fun read(): ByteArray?
}
