// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.android

import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import javax.crypto.AEADBadTagException
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

/** Encrypts the key of a database so that it can lie next to it. */
internal interface KeyWrap {
    /** Makes a new wrapping key for [name], in place of any other, and encrypts [key] with it. */
    fun wrap(name: String, key: ByteArray): ByteArray

    /** Null when [wrapped] is damaged or belongs to another name, or when the wrapping key is gone. */
    fun unwrap(name: String, wrapped: ByteArray): ByteArray?

    /** Deletes the wrapping key: what it has encrypted can never be read again. */
    fun delete(name: String)
}

/** AES-256-GCM with keys that never leave Android's key store. They also work while the screen is locked. */
internal class KeyStoreWrap(private val entries: KeyStoreEntries = KeyStoreEntries("obhijatra.database.")) : KeyWrap {
    override fun wrap(name: String, key: ByteArray): ByteArray = entries.use {
        val purposes = KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT
        val spec = KeyGenParameterSpec.Builder(entries.alias(name), purposes)
            .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
            .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
            .setKeySize(256)
            .build()
        val wrapping = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, ANDROID_KEY_STORE)
            .apply { init(spec) }
            .generateKey()
        val cipher = Cipher.getInstance(AES_GCM).apply {
            init(Cipher.ENCRYPT_MODE, wrapping)
            updateAAD(name.toByteArray())
        }
        byteArrayOf(FORMAT) + cipher.iv + cipher.doFinal(key)
    } ?: throw PhoneFault(PhoneFault.Code.KEYS_UNAVAILABLE)

    override fun unwrap(name: String, wrapped: ByteArray): ByteArray? {
        if (wrapped.size <= HEAD + TAG || wrapped[0] != FORMAT) return null
        return entries.use { store ->
            val wrapping = store.getKey(entries.alias(name), null) as? SecretKey ?: return@use null
            val cipher = Cipher.getInstance(AES_GCM).apply {
                init(Cipher.DECRYPT_MODE, wrapping, GCMParameterSpec(8 * TAG, wrapped, 1, NONCE))
                updateAAD(name.toByteArray())
            }
            try {
                cipher.doFinal(wrapped, HEAD, wrapped.size - HEAD)
            } catch (_: AEADBadTagException) {
                null
            }
        }
    }

    override fun delete(name: String) = entries.delete(name)

    private companion object {
        const val AES_GCM = "AES/GCM/NoPadding"

        /** Comes first in the file, so that a later version of the app can tell old files from its own. */
        const val FORMAT: Byte = 1
        const val NONCE = 12
        const val HEAD = 1 + NONCE
        const val TAG = 16
    }
}
