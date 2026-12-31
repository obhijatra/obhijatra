// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.crypto

import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive

/** The kinds of signed messages (contracts/crypto-v1.md, section 2). */
enum class Kind {
    SITE,
    ENROL,
    ENROLLED,
    REQUEST,
    PAGE,
    PACKAGE,
    RECEIPT;

    internal val type = "obhijatra-${name.lowercase()}+jws"
}

/** What a good message says, and the key that signed it. */
class Verified(val payload: JsonObject, val key: Jwk)

/** The largest signed message accepted, in characters. */
const val MAX_SIGNED = 1 shl 20

/** Signs a payload as a compact message (RFC 7515) of the given kind. As slow as the key is. */
fun sign(kind: Kind, payload: JsonObject, key: SigningKey): String {
    val header = """{"alg":"ES256","kid":"${key.jwk.kid}","typ":"${kind.type}"}"""
    val signed = "${base64url(header.utf8())}.${base64url(payload.toString().utf8())}"
    val signature = key.sign(signed.utf8())
    check(signature.size == P256.SIGNATURE) { "the key made a signature of ${signature.size} bytes" }
    return "$signed.${base64url(signature)}"
}

/**
 * The hash by which other messages name this one. It leaves out the signature, because for every ECDSA
 * signature there is a second one that is valid too.
 */
fun signedHash(message: String): String = sha256(message.substringBeforeLast('.'))

/**
 * Checks a message of the given kind against a key that is already trusted and returns its payload. Null
 * covers every way a message can be wrong; callers treat all of them the same.
 */
fun verify(message: String, kind: Kind, key: Jwk): JsonObject? = Parts.of(message)?.let { read(it, kind, key) }

/** Checks a message against several trusted keys and says which one signed it. */
fun verifyAny(message: String, kind: Kind, keys: Iterable<Jwk>): Verified? {
    val parts = Parts.of(message) ?: return null
    return keys.firstNotNullOfOrNull { key -> read(parts, kind, key)?.let { Verified(it, key) } }
}

/**
 * Reads a message whose key is inside it, as a site descriptor's is. This proves only that the sender holds
 * that key; the caller must compare the key with one it has reason to trust.
 */
fun verifySelfSigned(message: String, kind: Kind): Verified? {
    val parts = Parts.of(message) ?: return null
    val key = Jwk.of(strictOrNull(parts.payload)?.get("jwk")) ?: return null
    return read(parts, kind, key)?.let { Verified(it, key) }
}

/** The payload is not looked at before the signature over it is known to be good. */
private fun read(parts: Parts, kind: Kind, key: Jwk): JsonObject? {
    val expected = mapOf("alg" to "ES256", "kid" to key.kid, "typ" to kind.type)
    if (strictOrNull(parts.header) != expected.mapValues { JsonPrimitive(it.value) }) return null
    return if (key.signed(parts.signed.utf8(), parts.signature)) strictOrNull(parts.payload) else null
}

private fun strictOrNull(bytes: ByteArray): JsonObject? = try {
    parseStrictObject(bytes)
} catch (_: BadJsonException) {
    null
}

private class Parts(val header: ByteArray, val payload: ByteArray, val signature: ByteArray, val signed: String) {
    companion object {
        fun of(message: String): Parts? {
            if (message.length > MAX_SIGNED) return null
            val parts = message.split('.')
            if (parts.size != 3) return null
            val (header, payload, signature) = parts.map { fromBase64url(it) ?: return null }
            if (signature.size != P256.SIGNATURE) return null
            return Parts(header, payload, signature, message.substringBeforeLast('.'))
        }
    }
}
