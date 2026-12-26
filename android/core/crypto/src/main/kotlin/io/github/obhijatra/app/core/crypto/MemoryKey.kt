// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.crypto

import javax.crypto.SecretKey

/**
 * 32 secret bytes that this app holds in memory while a store is open: for boxes, or for [hmacSha256]. The
 * other keys that these take are in the phone's key store. Nothing prints or stores the bytes by accident.
 */
class MemoryKey private constructor(@Transient private var bytes: ByteArray?) : SecretKey {
    /** A copy, which the caller overwrites after use. Throws IllegalStateException when the key is gone. */
    @Synchronized
    override fun getEncoded(): ByteArray = checkNotNull(bytes) { "this key has been destroyed" }.copyOf()

    override fun getAlgorithm(): String = "AES"

    override fun getFormat(): String = "RAW"

    /**
     * Overwrites the key. A box that is being made at this moment still gets the whole key, or none. Copies
     * that Java made while the key was in use stay in memory until that memory is used for something else.
     */
    @Synchronized
    override fun destroy() {
        bytes?.fill(0)
        bytes = null
    }

    @Synchronized
    override fun isDestroyed(): Boolean = bytes == null

    override fun toString(): String = "MemoryKey"

    companion object {
        fun random(): MemoryKey = MemoryKey(randomBytes(KEY_SIZE))

        /** Keeps a copy of [bytes]. */
        fun of(bytes: ByteArray): MemoryKey {
            require(bytes.size == KEY_SIZE) { "a key has $KEY_SIZE bytes" }
            return MemoryKey(bytes.copyOf())
        }
    }
}
