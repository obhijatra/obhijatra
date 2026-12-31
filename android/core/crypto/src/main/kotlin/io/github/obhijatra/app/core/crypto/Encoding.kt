// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.crypto

import java.util.Base64

private val encoder = Base64.getUrlEncoder().withoutPadding()
private val decoder = Base64.getUrlDecoder()

/** Half of a surrogate pair is not text and becomes U+FFFD, as in the web app; Java would write "?". */
fun String.utf8(): ByteArray = wholeText(this).toByteArray(Charsets.UTF_8)

/** Throws [CharacterCodingException] on bytes that are not UTF-8. A byte-order mark stays in the text. */
fun text(bytes: ByteArray): String = bytes.decodeToString(throwOnInvalidSequence = true)

/** Puts the character for "unreadable" in place of every lonely half of a surrogate pair. */
fun wholeText(text: String): String {
    var at = firstLonelyHalf(text, 0)
    if (at < 0) return text
    val whole = StringBuilder(text)
    while (at >= 0) {
        whole[at] = '\ufffd'
        at = firstLonelyHalf(text, at + 1)
    }
    return whole.toString()
}

fun isWholeText(text: String): Boolean = firstLonelyHalf(text, 0) < 0

private fun firstLonelyHalf(text: String, from: Int): Int {
    var at = from
    while (at < text.length) {
        val c = text[at]
        when {
            !c.isSurrogate() -> at++
            c.isHighSurrogate() && at + 1 < text.length && text[at + 1].isLowSurrogate() -> at += 2
            else -> return at
        }
    }
    return -1
}

fun hex(bytes: ByteArray): String {
    val digits = "0123456789abcdef"
    val out = CharArray(bytes.size * 2)
    bytes.forEachIndexed { i, b ->
        out[2 * i] = digits[b.toInt() shr 4 and 15]
        out[2 * i + 1] = digits[b.toInt() and 15]
    }
    return String(out)
}

/** base64url without padding. */
fun base64url(bytes: ByteArray): String = encoder.encodeToString(bytes)

/** Reads strict base64url: no padding, no other characters, no stray bits. Null if it is not that. */
fun fromBase64url(text: String): ByteArray? {
    if ('=' in text) return null
    val bytes = try {
        decoder.decode(text)
    } catch (_: IllegalArgumentException) {
        return null
    }
    // Two texts must never stand for the same bytes, so the unused bits at the end must be zero.
    val tail = text.length % 4
    val rewritten = if (tail == 0) "" else base64url(bytes.copyOfRange(bytes.size - (tail - 1), bytes.size))
    return bytes.takeIf { text.endsWith(rewritten) }
}
