// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.crypto

/**
 * A P-256 key that signs for this phone. On a phone the private half stays inside Android's key store;
 * nothing here can ask for it.
 */
interface SigningKey {
    /** The point of the public key: x and y, 32 bytes each. */
    val x: ByteArray
    val y: ByteArray

    /** ECDSA with SHA-256 over [message], as r and s of 32 bytes each. Slow on a real phone. */
    fun sign(message: ByteArray): ByteArray
}
