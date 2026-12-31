// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

/**
 * The names by which a pattern asks for all signs that belong to letters, such as `\p{M}` or `\p{gc=Nonspacing_Mark}`
 * (contracts/xform-profile.md, section 3). Android knows more of them than Java elsewhere, and takes capitals, spaces,
 * dashes and underscores in them as they come.
 */
internal object MarkNames {
    private val PROPERTY = Regex("""\\([pP])\{([^\{\}]*)\}""")
    private val JOINS = Regex("""[\s_-]""")
    private val KIND = Regex("^(?:is|gc=|generalcategory=)")
    private val SHORT = mapOf("m" to "M", "mark" to "M", "mn" to "Mn", "nonspacingmark" to "Mn")
    private val ALL_MARKS = Regex("""\\p(?:M|\{Mn?\})""")

    /** Writes each of these names in the way that is known everywhere. */
    fun shortened(pattern: String): String = PROPERTY.replace(pattern) { property ->
        val (letter, name) = property.destructured
        SHORT[name.replace(JOINS, "").lowercase().replace(KIND, "")]?.let { "\\$letter{$it}" } ?: property.value
    }

    fun areIn(pattern: String): Boolean = ALL_MARKS.containsMatchIn(shortened(pattern))
}
