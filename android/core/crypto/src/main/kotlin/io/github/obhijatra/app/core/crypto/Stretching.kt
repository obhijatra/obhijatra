// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.crypto

import javax.crypto.Mac
import javax.crypto.SecretKey
import javax.crypto.spec.SecretKeySpec
import org.bouncycastle.crypto.generators.Argon2BytesGenerator
import org.bouncycastle.crypto.params.Argon2Parameters

/** How slow a PIN is to try. [memory] is in KiB. */
data class StretchCost(val memory: Int, val passes: Int, val lanes: Int)

/** Argon2id: turns a PIN into 32 bytes, slowly on purpose. The caller overwrites them after use. */
fun stretch(pin: String, salt: ByteArray, cost: StretchCost): ByteArray {
    val parameters = Argon2Parameters.Builder(Argon2Parameters.ARGON2_id)
        .withVersion(Argon2Parameters.ARGON2_VERSION_13)
        .withMemoryAsKB(cost.memory)
        .withIterations(cost.passes)
        .withParallelism(cost.lanes)
        .withSalt(salt)
        .build()
    val password = pin.utf8()
    val out = ByteArray(KEY_SIZE)
    Argon2BytesGenerator().apply { init(parameters) }.generateBytes(password, out)
    password.fill(0)
    return out
}

fun hmacSha256(key: SecretKey, message: ByteArray): ByteArray = Mac.getInstance(HMAC).run {
    init(key)
    doFinal(message)
}

/** HKDF with SHA-256 (RFC 5869): makes a key for one purpose, which [info] names, out of a secret. */
fun hkdfSha256(secret: ByteArray, salt: ByteArray, info: ByteArray, size: Int = KEY_SIZE): ByteArray {
    val extracted = hmacSha256(SecretKeySpec(if (salt.isEmpty()) ByteArray(HASH_SIZE) else salt, HMAC), secret)
    val key = SecretKeySpec(extracted, HMAC)
    extracted.fill(0)
    val out = ByteArray(size)
    var block = ByteArray(0)
    for (n in 0 until (size + HASH_SIZE - 1) / HASH_SIZE) {
        block = hmacSha256(key, block + info + (n + 1).toByte())
        block.copyInto(out, n * HASH_SIZE, 0, minOf(HASH_SIZE, size - n * HASH_SIZE))
    }
    block.fill(0)
    return out
}

internal const val KEY_SIZE = 32
private const val HASH_SIZE = 32
private const val HMAC = "HmacSHA256"
