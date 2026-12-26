// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.phone

import io.github.obhijatra.app.core.crypto.SigningKey

/**
 * Keys that live in the phone's key store and never leave it. Each has a name. Calls may take a second on
 * a slow phone, so they are never made on the main thread. Faults come out as [PhoneFault].
 */
interface PhoneKeys {
    /** Makes a new P-256 key for signing. A key that already has this name is replaced. */
    fun createSigningKey(name: String): SigningKey

    fun signingKey(name: String): SigningKey?

    /**
     * Makes an HMAC-SHA256 key, such as the phone's part of a PIN. A key that already has this name is
     * replaced. With [onlyUnlocked] it works only while the phone itself is unlocked, where the phone can
     * hold it to that; what is sent in the background must do without such a key.
     */
    fun createFactor(name: String, onlyUnlocked: Boolean = true)

    /** HMAC-SHA256 of [message] with the named factor, or null when there is no such key. */
    fun factor(name: String, message: ByteArray): ByteArray?

    fun delete(name: String)

    fun names(): Set<String>
}
