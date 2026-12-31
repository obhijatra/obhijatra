// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.crypto

import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive

/** A public P-256 key whose point is known to lie on the curve. */
class Jwk private constructor(private val rawX: ByteArray, private val rawY: ByteArray) {
    /** The coordinates in base64url. */
    val x: String = base64url(rawX)
    val y: String = base64url(rawY)

    /** The key's ID (RFC 7638). That of a site's key is the site's fingerprint. */
    val kid: String = sha256Base64url("""{"crv":"P-256","kty":"EC","x":"$x","y":"$y"}""")

    fun toJson(): JsonObject =
        JsonObject(mapOf("kty" to "EC", "crv" to "P-256", "x" to x, "y" to y).mapValues { JsonPrimitive(it.value) })

    internal fun signed(message: ByteArray, signature: ByteArray): Boolean = P256.verify(rawX, rawY, signature, message)

    override fun equals(other: Any?): Boolean = other is Jwk && other.x == x && other.y == y

    override fun hashCode(): Int = x.hashCode()

    override fun toString(): String = "Jwk($kid)"

    companion object {
        /** Checks a key from outside and keeps only its public parts. Null if it is not a P-256 key. */
        fun of(value: JsonElement?): Jwk? {
            val key = value as? JsonObject ?: return null
            if (key["kty"].asText() != "EC" || key["crv"].asText() != "P-256") return null
            val x = key["x"].asText()?.let(::fromBase64url) ?: return null
            val y = key["y"].asText()?.let(::fromBase64url) ?: return null
            return of(x, y)
        }

        fun of(x: ByteArray, y: ByteArray): Jwk? = if (P256.hasPoint(x, y)) Jwk(x.copyOf(), y.copyOf()) else null
    }
}

val SigningKey.jwk: Jwk
    get() = checkNotNull(Jwk.of(x, y)) { "not a P-256 key" }
