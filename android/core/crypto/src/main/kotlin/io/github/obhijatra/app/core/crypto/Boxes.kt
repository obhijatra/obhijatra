// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.crypto

import java.security.GeneralSecurityException
import javax.crypto.BadPaddingException
import javax.crypto.Cipher
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonElement

/** A box was changed, moved to another place, or made with another key. */
class DamagedException(cause: Throwable? = null) : GeneralSecurityException("damaged", cause)

private const val NONCE = 12
private const val TAG = 16

/**
 * Encrypts bytes for one place in the store with AES-256-GCM. [place] names that place and is checked when
 * opening, so a value copied to another place does not open there. The result is nonce and ciphertext together.
 */
fun lockBytes(key: SecretKey, place: String, plain: ByteArray): ByteArray {
    val cipher = Cipher.getInstance("AES/GCM/NoPadding")
    // The cipher picks the random nonce: Android's key store does not take one from outside.
    cipher.init(Cipher.ENCRYPT_MODE, key)
    check(cipher.iv.size == NONCE) { "a nonce of ${cipher.iv.size} bytes" }
    cipher.updateAAD(place.utf8())
    val box = cipher.iv.copyOf(NONCE + plain.size + TAG)
    val written = cipher.doFinal(plain, 0, plain.size, box, NONCE)
    check(written == plain.size + TAG) { "a box of $written bytes" }
    return box
}

/** Reverses [lockBytes]. Throws [DamagedException] if anything about the value or its place has changed. */
fun openBytes(key: SecretKey, place: String, box: ByteArray): ByteArray {
    if (box.size < NONCE + TAG) throw DamagedException()
    val cipher = Cipher.getInstance("AES/GCM/NoPadding")
    cipher.init(Cipher.DECRYPT_MODE, key, GCMParameterSpec(TAG * 8, box, 0, NONCE))
    cipher.updateAAD(place.utf8())
    return try {
        cipher.doFinal(box, NONCE, box.size - NONCE)
    } catch (e: BadPaddingException) {
        throw DamagedException(e)
    }
}

fun lockJson(key: SecretKey, place: String, value: JsonElement): ByteArray =
    lockBytes(key, place, value.toString().utf8())

/** The box proves that this app wrote the value, so the reader need not be strict. */
fun openJson(key: SecretKey, place: String, box: ByteArray): JsonElement =
    Json.parseToJsonElement(text(openBytes(key, place, box)))
