// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.Jwk
import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.core.crypto.fromBase64url
import io.github.obhijatra.app.core.crypto.parseStrictObject
import io.github.obhijatra.app.core.crypto.text
import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.sync.device.phone.HttpAnswer
import io.github.obhijatra.app.sync.device.vault.json
import io.github.obhijatra.app.sync.device.vault.with
import java.io.IOException
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.delay
import kotlinx.serialization.json.JsonObject

/** What a server answers. */
class Reply(
    val status: Int = 200,
    val body: ByteArray = ByteArray(0),
    val headers: Map<String, String> = emptyMap(),
    /** The connection breaks after so many bytes of the body. */
    val cutAt: Int = Int.MAX_VALUE,
    /** It does not break there, but nothing more comes. */
    val stalls: Boolean = false,
    /** Every 64 KiB of the body are on their way for so many milliseconds. */
    val pieceTakes: Long = 0
) {
    fun cut(at: Int, stalls: Boolean = false) = Reply(status, body, headers, at, stalls, pieceTakes)

    fun slowly(pieceTakes: Long) = Reply(status, body, headers, cutAt, stalls, pieceTakes)
}

fun reply(body: JsonObject, headers: Map<String, String> = emptyMap(), status: Int = 200) =
    Reply(status, body.toString().utf8(), mapOf("Content-Type" to "application/json") + headers)

/** An answer as it arrives, in pieces. */
class ArrivingAnswer(private val reply: Reply) : HttpAnswer {
    private var at = 0
    override val status = reply.status

    override fun header(name: String): String? =
        reply.headers.entries.find { it.key.equals(name, ignoreCase = true) }?.value

    override suspend fun read(): ByteArray? {
        if (at >= reply.cutAt) if (reply.stalls) awaitCancellation() else throw IOException("connection reset")
        if (at == reply.body.size) return null
        val end = minOf(reply.body.size, reply.cutAt, at + PIECE)
        if (reply.pieceTakes > 0) delay(reply.pieceTakes * (end - at) / PIECE)
        return reply.body.copyOfRange(at, end).also { at = end }
    }

    override fun close() = Unit

    private companion object {
        const val PIECE = 64 shl 10
    }
}

/** A phone as the server knows it. */
class ServerDevice(val id: String, val account: String, val request: Jwk, val record: Jwk) {
    /** "active", "device_revoked" or "account_disabled". */
    var status = "active"

    /** A stolen phone: its records are refused as well. */
    var refused = false

    /** The number and the hash of its last package, to check the chain. */
    var seq = 0L
    var last = ""
    val checkIns = mutableListOf<JsonObject>()
}

/** The key that a message says it was signed with. */
fun claimedKid(message: String): String? =
    fromBase64url(message.substringBefore('.'))?.let { parseStrictObject(text(it))["kid"].asText() }
