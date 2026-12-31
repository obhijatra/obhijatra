// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.crypto

private const val LETTERS = "abcdefghijklmnopqrstuvwxyz234567"

/**
 * The short text by which people compare the public key of a form (contracts/osp-v1.md, section 4), for
 * example "k7qd 2m4x p3ab 6wzt n5hc". Everything that shows a key shows this same text.
 */
fun fingerprintOf(recipient: String): String {
    val sum = rawSha256(recipient.utf8())
    // Base32: five bits for each letter. Twenty letters need the first 100 bits.
    val letters = (0 until 100 step 5).map { bit ->
        val two = (sum[bit / 8].toInt() and 255 shl 8) or (sum[bit / 8 + 1].toInt() and 255)
        LETTERS[two shr (11 - bit % 8) and 31]
    }
    return letters.chunked(4).joinToString(" ") { it.joinToString("") }
}

/** The part of a site's fingerprint that a person compares with the administrator's screen. */
fun shortFingerprint(fingerprint: String): String = fingerprint.take(12)
