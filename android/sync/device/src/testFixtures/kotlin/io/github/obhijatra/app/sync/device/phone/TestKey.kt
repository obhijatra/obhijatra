// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.phone

import io.github.obhijatra.app.core.crypto.SigningKey
import io.github.obhijatra.app.core.crypto.base64url
import io.github.obhijatra.app.core.crypto.derToRaw
import io.github.obhijatra.app.core.crypto.utf8
import java.math.BigInteger
import java.security.KeyPairGenerator
import java.security.PrivateKey
import java.security.Signature
import java.security.interfaces.ECPublicKey
import java.security.spec.ECGenParameterSpec

/** A signing key in plain memory: of a phone whose key store is made up, or of a made-up server. */
class TestKey private constructor(private val key: PrivateKey, public: ECPublicKey) : SigningKey {
    override val x = fixed(public.w.affineX)
    override val y = fixed(public.w.affineY)

    override fun sign(message: ByteArray): ByteArray = derToRaw(
        Signature.getInstance("SHA256withECDSA").run {
            initSign(key)
            update(message)
            sign()
        }
    )

    /** Signs whatever text it is given as the header and the payload, right or wrong. */
    fun signRaw(header: String, payload: String): String {
        val signed = "${base64url(header.utf8())}.${base64url(payload.utf8())}"
        return "$signed.${base64url(sign(signed.utf8()))}"
    }

    private fun fixed(number: BigInteger): ByteArray {
        val bytes = number.toByteArray().takeLast(SIZE).toByteArray()
        return ByteArray(SIZE - bytes.size) + bytes
    }

    companion object {
        private const val SIZE = 32

        fun make(): TestKey {
            val pair = KeyPairGenerator.getInstance("EC").run {
                initialize(ECGenParameterSpec("secp256r1"))
                generateKeyPair()
            }
            return TestKey(pair.private, pair.public as ECPublicKey)
        }
    }
}
