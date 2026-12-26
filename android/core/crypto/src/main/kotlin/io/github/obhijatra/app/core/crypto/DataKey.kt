// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.crypto

import javax.crypto.SecretKey

// How a PIN opens a store (contracts/crypto-v1.md, section 4):
//
//   secret = stretch(PIN, salt)
//   answer = HMAC(key that the phone's key store does not give out, secret)
//   data key is wrapped with HKDF(secret | answer, salt)
//
// Neither the PIN alone nor a copy of the phone's files without its key store opens anything.

/** Wraps a person's data key. The salt is new every time: 16 random bytes. */
fun wrapDataKey(key: MemoryKey, person: String, secret: ByteArray, answer: ByteArray, salt: ByteArray): ByteArray {
    val plain = key.encoded
    return withWrappingKey(secret, answer, salt) { lockBytes(it, wrappedFor(person), plain) }.also { plain.fill(0) }
}

/** Returns null when the PIN was wrong. */
fun unwrapDataKey(box: ByteArray, person: String, secret: ByteArray, answer: ByteArray, salt: ByteArray): MemoryKey? =
    withWrappingKey(secret, answer, salt) {
        try {
            val plain = openBytes(it, wrappedFor(person), box)
            MemoryKey.of(plain).also { plain.fill(0) }
        } catch (_: DamagedException) {
            null
        }
    }

private fun wrappedFor(person: String) = "obhijatra-vault/1|$person|data-key"

private fun <T> withWrappingKey(secret: ByteArray, answer: ByteArray, salt: ByteArray, use: (SecretKey) -> T): T {
    val both = secret + answer
    val raw = hkdfSha256(both, salt, "obhijatra/vault/v1".utf8())
    val key = MemoryKey.of(raw)
    both.fill(0)
    raw.fill(0)
    return try {
        use(key)
    } finally {
        key.destroy()
    }
}
