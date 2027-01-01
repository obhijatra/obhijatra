// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.office

import io.github.obhijatra.app.core.crypto.Kind
import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.core.crypto.fromBase64url
import io.github.obhijatra.app.core.crypto.parseStrictObject
import io.github.obhijatra.app.core.crypto.sign
import io.github.obhijatra.app.core.crypto.signedHash
import io.github.obhijatra.app.core.network.MadeUpOffice
import io.github.obhijatra.app.core.network.OfficeServer
import io.github.obhijatra.app.sync.device.phone.HttpRequest
import io.github.obhijatra.app.sync.device.sync.EnrolmentLink
import io.github.obhijatra.app.sync.device.sync.MadeUpServer
import io.github.obhijatra.app.sync.device.sync.Reply
import io.github.obhijatra.app.sync.device.sync.readLink
import io.github.obhijatra.app.sync.device.sync.reply
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.put

/**
 * Somebody who knows the ID of an office's [site], which is no secret, and has everything else of his own: the key, the
 * certificates and the codes. Whatever phone believes him, he signs for all its records and keeps none of them.
 */
internal class Impostor(private val site: String) {
    private val certificates = MadeUpOffice("Obhijatra 127.0.0.1")
    private val server = MadeUpServer(System::currentTimeMillis, id = site).apply {
        tls = listOf(certificates.top.listed)
    }

    /** From now on he answers on this port. */
    fun standAt(port: Int): OfficeServer {
        server.url = "https://127.0.0.1:$port"
        return OfficeServer(certificates.chain, port) { request ->
            val (head, body) = request.split("\r\n\r\n", limit = 2)
            val (method, path) = head.lines().first().split(' ')
            val headers = head.lines().drop(1).associate { it.substringBefore(": ") to it.substringAfter(": ") }
            val asked = HttpRequest(method, server.url + path, headers, body.toByteArray(Charsets.ISO_8859_1))
            val reply = synchronized(server) { if (path == "/osp/v1/packages") take(asked) else server.handle(asked) }
            val more = reply.headers + ("Content-Length" to "${reply.body.size}")
            val first = "HTTP/1.1 ${reply.status} OK\r\n"
            write((first + more.entries.joinToString("") { "${it.key}: ${it.value}\r\n" } + "\r\n").encodeToByteArray())
            write(reply.body)
        }
    }

    /** A code that looks like one of the office. */
    fun link(): EnrolmentLink = readLink(server.link(server.newCode()))

    private fun take(request: HttpRequest): Reply {
        val sent = parseStrictObject(checkNotNull(request.body)).getValue("packages").jsonArray
        val results = sent.map { sign(it.jsonObject["manifest"].asText().orEmpty()) }
        return reply(buildJsonObject { put("results", JsonArray(results)) })
    }

    /** "The office has this record." He needs to read nothing of it for that. */
    private fun sign(manifest: String): JsonObject {
        val said = parseStrictObject(checkNotNull(fromBase64url(manifest.split('.')[1])))
        val receipt = buildJsonObject {
            put("v", 1)
            put("site", site)
            for (name in listOf("device", "package", "instance")) put(name, said.getValue(name))
            put("manifest", signedHash(manifest))
            put("status", "accepted")
            put("reason", "")
            put("at", server.now)
        }
        return buildJsonObject {
            put("package", said.getValue("package"))
            put("state", "complete")
            put("receipt", sign(Kind.RECEIPT, receipt, server.key))
        }
    }
}
