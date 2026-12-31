// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.crypto

import java.math.BigInteger
import java.security.GeneralSecurityException
import java.security.KeyFactory
import java.security.Signature
import java.security.spec.X509EncodedKeySpec

/** The curve of every signature in version 1 of the contract. */
internal object P256 {
    const val FIELD = 32
    const val SIGNATURE = 2 * FIELD

    private val p = BigInteger("ffffffff00000001000000000000000000000000ffffffffffffffffffffffff", 16)
    private val n = BigInteger("ffffffff00000000ffffffffffffffffbce6faada7179e84f3b9cac2fc632551", 16)
    private val b = BigInteger("5ac635d8aa3a93e7b3ebbd55769886bc651d06b0cc53b0f63bce3c3e27d2604b", 16)
    private val two = BigInteger.valueOf(2)
    private val three = BigInteger.valueOf(3)

    /**
     * What stands before the two coordinates in the usual file form of a P-256 key (SubjectPublicKeyInfo). A
     * key in this form names its curve, which every platform reads; curves given as numbers are not always.
     */
    private val head = BigInteger("3059301306072a8648ce3d020106082a8648ce3d03010703420004", 16).toByteArray()

    /** True for x and y of 32 bytes each that are a point of the curve: y² = x³ - 3x + b. */
    fun hasPoint(x: ByteArray, y: ByteArray): Boolean {
        if (x.size != FIELD || y.size != FIELD) return false
        val (bx, by) = BigInteger(1, x) to BigInteger(1, y)
        if (bx >= p || by >= p) return false
        return by.modPow(two, p) == (bx.modPow(three, p) - three * bx + b).mod(p)
    }

    /** Checks a signature (r and s, 32 bytes each) by a point for which [hasPoint] is true. */
    fun verify(x: ByteArray, y: ByteArray, signature: ByteArray, message: ByteArray): Boolean {
        if (signature.size != SIGNATURE) return false
        // Some versions of Java took a signature of zeros for a good one.
        if (!inRange(signature.copyOf(FIELD)) || !inRange(signature.copyOfRange(FIELD, SIGNATURE))) return false
        return try {
            val key = KeyFactory.getInstance("EC").generatePublic(X509EncodedKeySpec(head + x + y))
            Signature.getInstance("SHA256withECDSA").run {
                initVerify(key)
                update(message)
                verify(rawToDer(signature))
            }
        } catch (_: GeneralSecurityException) {
            false
        }
    }

    private fun inRange(number: ByteArray) = BigInteger(1, number).let { it.signum() > 0 && it < n }
}
