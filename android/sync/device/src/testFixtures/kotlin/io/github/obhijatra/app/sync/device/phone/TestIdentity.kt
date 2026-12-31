// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.phone

import java.io.ByteArrayOutputStream
import java.io.InputStream
import kage.Age
import kage.crypto.mlkem.MlKem768X25519Identity

/** Somebody who can open sealed records: a made-up site, or the holder of a form's key. */
class TestIdentity private constructor(private val identity: MlKem768X25519Identity) {
    /** The key that records are sealed to. */
    val recipient: String = identity.recipient().encodeToString()

    /** Opens a sealed file. Throws when it was sealed for others, cut off or changed. */
    fun open(sealed: InputStream): ByteArray =
        ByteArrayOutputStream().also { Age.decryptStream(listOf(identity), sealed, it) }.toByteArray()

    fun open(sealed: ByteArray): ByteArray = open(sealed.inputStream())

    companion object {
        fun make() = TestIdentity(MlKem768X25519Identity.new())

        /** One whose secret is known, such as that of the published vectors. */
        fun of(secret: String) = TestIdentity(MlKem768X25519Identity.decode(secret))
    }
}
