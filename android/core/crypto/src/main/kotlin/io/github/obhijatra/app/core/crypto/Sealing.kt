// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.crypto

import java.io.ByteArrayOutputStream
import java.io.FilterOutputStream
import java.io.InputStream
import java.io.OutputStream
import kage.Age
import kage.crypto.mlkem.MlKem768X25519Recipient

/** What sealing did to a file. */
data class Sealed(
    /** The file as it was. */
    val plain: Digest,
    /** The file as it will be sent. */
    val sealed: Digest
)

/** True for a key that records can be sealed to: an age hybrid post-quantum recipient. */
fun isRecipient(text: String): Boolean = recipientOf(text) != null

/**
 * Seals what is left in [source] with age (contracts/crypto-v1.md, section 3), so that each of the
 * [recipients] can open it. It goes piece by piece: a long video needs no more memory than a photo. Neither
 * stream is closed. When reading or writing fails, what was written so far is worth nothing.
 */
fun seal(recipients: List<String>, source: InputStream, sink: OutputStream): Sealed {
    require(recipients.isNotEmpty()) { "nobody to seal to" }
    val keys = recipients.map { requireNotNull(recipientOf(it)) { "not a hybrid recipient" } }
    val plain = Hasher()
    val sealed = HashedOutput(sink)
    val age = Age.encryptStream(keys, sealed)
    val piece = ByteArray(PIECE)
    while (true) {
        val n = source.read(piece)
        if (n < 0) break
        plain.add(piece, 0, n)
        age.write(piece, 0, n)
    }
    // Writes the last piece, which says that the file is complete. A file that failed must not get one.
    age.close()
    return Sealed(plain.digest(), sealed.hasher.digest())
}

/** Seals something small. */
fun seal(recipients: List<String>, plain: ByteArray): ByteArray =
    ByteArrayOutputStream().also { seal(recipients, plain.inputStream(), it) }.toByteArray()

private fun recipientOf(text: String): MlKem768X25519Recipient? {
    if (!text.startsWith("age1pq1")) return null
    // The library throws a different exception for every way in which a key can be wrong.
    return runCatching { MlKem768X25519Recipient.decode(text) }.getOrNull()
}

/** Closing ends the sealed file, not the stream below: its owner still has to bring it safely to the disk. */
private class HashedOutput(private val sink: OutputStream) : FilterOutputStream(sink) {
    val hasher = Hasher()

    override fun write(byte: Int) = write(byteArrayOf(byte.toByte()), 0, 1)

    override fun write(bytes: ByteArray, offset: Int, length: Int) {
        sink.write(bytes, offset, length)
        hasher.add(bytes, offset, length)
    }

    override fun close() = flush()
}
