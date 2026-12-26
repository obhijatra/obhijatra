// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.TextAlignment
import io.github.obhijatra.app.engine.api.TextStyle

/** Only styles and addresses that cannot fetch anything, start anything or cover the screen. */
internal object Styles {
    private val COLOUR =
        Regex("""#[0-9a-f]{3,8}|[a-z]{3,20}|(?:rgb|hsl)a?\([\d\s.,%/]{1,40}\)""", RegexOption.IGNORE_CASE)
    private val SIZE = Regex(
        """\d{1,3}(?:\.\d{1,3})?(?:px|pt|em|rem|%)|(?:x{1,2}-)?(?:small|large)|medium|smaller|larger""",
        RegexOption.IGNORE_CASE
    )
    private val FAMILY = Regex("""[\p{L}\p{N}\s,'"-]{1,100}""")
    private val ADDRESS = Regex("""^(?:https?://|mailto:|tel:)""", RegexOption.IGNORE_CASE)
    private val ALIGNMENTS =
        mapOf("left" to TextAlignment.LEFT, "center" to TextAlignment.CENTRE, "right" to TextAlignment.RIGHT)

    fun isSafeAddress(address: String): Boolean = ADDRESS.containsMatchIn(address)

    /** Null when nothing in it is known and safe. */
    fun read(style: String): TextStyle? {
        val given = style.split(';').associate {
            it.substringBefore(':').trim().lowercase() to it.substringAfter(':', "").trim()
        }

        fun safe(name: String, pattern: Regex) = given[name]?.takeIf(pattern::matches)
        val read = TextStyle(
            colour = safe("color", COLOUR),
            fontFamily = safe("font-family", FAMILY),
            fontSize = safe("font-size", SIZE),
            align = given["text-align"]?.let { ALIGNMENTS[it.lowercase()] }
        )
        return read.takeIf { it != TextStyle() }
    }
}
