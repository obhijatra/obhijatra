// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.files

/**
 * Which files a question takes, as a form says it: kinds and endings with commas between them. What was chosen is
 * checked too, because the window that Android shows cannot be held to every rule.
 */
internal class Accept(text: String?) {
    private val wanted = text.orEmpty().split(',').map { it.trim().lowercase() }.filter(String::isNotEmpty)

    val takesAll = wanted.isEmpty() || "*/*" in wanted

    /** Whether only photos and films are wanted, for which the phone has a better window to choose from. */
    val onlyPictures = !takesAll && wanted.all { it.startsWith("image/") }
    val onlyFilms = !takesAll && wanted.all { it.startsWith("video/") }

    /** For Android's window. A kind it has no name for opens the window to all files. */
    fun types(typeOf: (extension: String) -> String?): List<String> {
        if (takesAll) return listOf("*/*")
        val types = wanted.map { if (it.startsWith('.')) typeOf(it.drop(1)) else it }
        return if (null in types) listOf("*/*") else types.filterNotNull().distinct()
    }

    fun takes(name: String?, type: String): Boolean = takesAll ||
        wanted.any {
            when {
                it.startsWith('.') -> name.orEmpty().lowercase().endsWith(it)
                it.endsWith("/*") -> type.lowercase().startsWith(it.dropLast(1))
                else -> type.lowercase() == it
            }
        }
}
