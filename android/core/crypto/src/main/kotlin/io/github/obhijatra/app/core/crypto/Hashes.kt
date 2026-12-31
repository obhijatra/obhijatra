// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.crypto

import java.io.InputStream
import java.security.MessageDigest

/** The SHA-256 of a file, in lower-case hex, and its size in bytes. */
data class Digest(val sha256: String, val size: Long)

/** SHA-256 in lower-case hex, the form used in every contract. */
fun sha256(bytes: ByteArray): String = hex(rawSha256(bytes))

fun sha256(text: String): String = sha256(text.utf8())

fun sha256Base64url(bytes: ByteArray): String = base64url(rawSha256(bytes))

fun sha256Base64url(text: String): String = sha256Base64url(text.utf8())

/** Hashes what is left in a stream, of any size, and does not close it. */
fun digestOf(source: InputStream): Digest {
    val hasher = Hasher()
    val piece = ByteArray(PIECE)
    while (true) {
        val n = source.read(piece)
        if (n < 0) return hasher.digest()
        hasher.add(piece, 0, n)
    }
}

/** Hashes and counts bytes that arrive piece by piece. */
class Hasher {
    private val sha = MessageDigest.getInstance("SHA-256")
    private var size = 0L

    fun add(piece: ByteArray, offset: Int = 0, length: Int = piece.size) {
        sha.update(piece, offset, length)
        size += length
    }

    /** Ends the count: the next [add] begins a new one. */
    fun digest(): Digest = Digest(hex(sha.digest()), size).also { size = 0 }
}

internal const val PIECE = 1 shl 16

internal fun rawSha256(bytes: ByteArray): ByteArray = MessageDigest.getInstance("SHA-256").digest(bytes)
