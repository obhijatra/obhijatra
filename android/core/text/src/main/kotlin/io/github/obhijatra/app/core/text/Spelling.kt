// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.core.text

import java.text.Normalizer
import java.util.Locale

// The same word can be typed in ways that look alike. contracts/xform-profile.md, section 3, says which one is
// kept; contracts/vectors/spelling.json has examples.

/**
 * The letters of India and Bangladesh with a dot below that NFC takes apart, although a keyboard has a key for them:
 * Unicode's composition exclusions for these scripts, by what NFC makes of them.
 */
private val dotted: Map<String, String> = (
    "\u0958\u0959\u095A\u095B\u095C\u095D\u095E\u095F" + // Devanagari
        "\u09DC\u09DD\u09DF" + // Bangla
        "\u0A33\u0A36\u0A59\u0A5A\u0A5B\u0A5E" + // Gurmukhi
        "\u0B5C\u0B5D" // Odia
    ).map(Char::toString).associateBy(::withDotsApart)

private val TWO_SIGNS = Regex("[\\s\\S][\u093C\u09BC\u0A3C\u0B3C]")

/** Before these, NFC changes nothing. Most codes, numbers and English words end here. */
private const val FIRST_MARK = '\u0300'

/**
 * Text in the one form in which it is kept: NFC, but with য় and its like as one sign. Whatever comes from outside, such
 * as what a person types or scans, goes through this before it is kept or compared; forms, their files and lists come
 * from the server in this form.
 */
fun composed(text: String): String {
    val apart = withDotsApart(text)
    return if (apart.all { it < FIRST_MARK }) apart else TWO_SIGNS.replace(apart) { dotted[it.value] ?: it.value }
}

/**
 * The same text with the dot below such a letter as a sign of its own, which is plain NFC. This is for putting text in
 * order, because ড় then comes right after ড and not behind the whole alphabet, and for finding a part of a word.
 */
fun withDotsApart(text: String): String =
    if (text.all { it < FIRST_MARK }) text else Normalizer.normalize(text, Normalizer.Form.NFC)

/** Text for a search, to which neither capitals nor the way a letter was typed matter. ড finds ড় as well. */
fun forSearch(text: String): String = withDotsApart(text).lowercase(Locale.ROOT)
