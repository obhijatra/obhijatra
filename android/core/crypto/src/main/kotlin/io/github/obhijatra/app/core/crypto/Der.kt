// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.crypto

import java.math.BigInteger

// An ECDSA signature is a pair of numbers, r and s. Signed messages carry them as 32 bytes each; Java and
// Android's key store use DER: SEQUENCE { INTEGER r, INTEGER s }, each as short as possible.

private const val SEQUENCE: Byte = 0x30
private const val INTEGER: Byte = 0x02

/** Turns a signature as Java and Android make it into r and s of 32 bytes each. Throws IllegalArgumentException. */
fun derToRaw(der: ByteArray): ByteArray {
    // Both numbers of P-256 fit in 33 bytes, so every length is a single byte.
    require(der.size in 8..72 && der[0] == SEQUENCE && der[1].toInt() == der.size - 2) { "not a signature" }
    val second = 4 + der[3]
    require(der[2] == INTEGER && der[3] > 0 && second + 2 < der.size) { "not a signature" }
    require(der[second] == INTEGER && der[second + 1].toInt() == der.size - second - 2) { "not a signature" }
    return fixed(der.copyOfRange(4, second)) + fixed(der.copyOfRange(second + 2, der.size))
}

/** Turns r and s of 32 bytes each into the form that Java and Android check. */
fun rawToDer(raw: ByteArray): ByteArray {
    require(raw.size == P256.SIGNATURE) { "not a signature" }
    val body = integer(raw.copyOf(P256.FIELD)) + integer(raw.copyOfRange(P256.FIELD, raw.size))
    return byteArrayOf(SEQUENCE, body.size.toByte()) + body
}

/** toByteArray puts a zero before a number whose first bit is set, as DER does, and drops all others. */
private fun integer(number: ByteArray): ByteArray {
    val short = BigInteger(1, number).toByteArray()
    return byteArrayOf(INTEGER, short.size.toByte()) + short
}

private fun fixed(number: ByteArray): ByteArray {
    val digits = number.dropWhile { it == 0.toByte() }.toByteArray()
    require(digits.size <= P256.FIELD) { "not a signature" }
    return ByteArray(P256.FIELD - digits.size) + digits
}
