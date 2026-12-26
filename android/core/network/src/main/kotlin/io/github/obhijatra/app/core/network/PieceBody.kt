// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.network

import io.github.obhijatra.app.sync.device.phone.HttpRequest
import okhttp3.MediaType
import okhttp3.RequestBody
import okio.BufferedSink

private const val PIECE = 64 * 1024

/** Null where HTTP knows no body; every other method sends an empty one, so that its length is stated. */
internal fun bodyOf(request: HttpRequest): RequestBody? =
    request.body?.let(::PieceBody) ?: PieceBody(ByteArray(0)).takeIf { request.method !in setOf("GET", "HEAD") }

/** Hands over the bytes piece by piece: OkHttp's own body first makes a second copy of all of them. */
private class PieceBody(private val bytes: ByteArray) : RequestBody() {
    /** The caller's headers say what it is. */
    override fun contentType(): MediaType? = null

    override fun contentLength(): Long = bytes.size.toLong()

    override fun isOneShot(): Boolean = true

    override fun writeTo(sink: BufferedSink) {
        for (start in bytes.indices step PIECE) sink.write(bytes, start, minOf(PIECE, bytes.size - start))
    }
}
