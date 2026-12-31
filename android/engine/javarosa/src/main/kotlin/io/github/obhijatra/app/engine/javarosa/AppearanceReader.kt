// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Appearance
import io.github.obhijatra.app.engine.api.CalendarKind
import io.github.obhijatra.app.engine.api.CaptureStyle
import io.github.obhijatra.app.engine.api.Columns
import io.github.obhijatra.app.engine.api.DateStyle
import io.github.obhijatra.app.engine.api.ListPart
import io.github.obhijatra.app.engine.api.MapUse
import io.github.obhijatra.app.engine.api.RangeStyle

/** Reads the appearance words of a question or group. Words it does not know stay in [Appearance.others]. */
internal class AppearanceReader private constructor(private val text: String) {
    private val tokens = split(text)
    private val plain: Set<String> = tokens.filter { '(' !in it }.map { it.lowercase() }.toSet()
    private val used = HashSet<String>()

    /** All are asked for, also after the first is found, so that none of them is left over as unknown. */
    private fun has(vararg words: String): Boolean {
        val found = words.filter { it in plain }
        used.addAll(found)
        return found.isNotEmpty()
    }

    private fun startingWith(prefix: String): String? =
        tokens.firstOrNull { it.startsWith(prefix, ignoreCase = true) }?.also { used.add(it.lowercase()) }

    /** The value that the last word with one stands for. */
    private fun <T> last(meaning: (String) -> T?): T? =
        plain.filter { word -> (meaning(word) != null).also { if (it) used.add(word) } }.lastOrNull()?.let(meaning)

    private fun read(): Appearance {
        val search = startingWith("search(")
        val known = Appearance(
            text = text,
            width = last { word -> numberAfter("w", word) },
            columns = last(::columnsOf),
            calendar = last { word -> CALENDARS[word] },
            quick = has("quick") || plain.any { it.startsWith("quickcompact") },
            minimal = has("minimal"),
            autocomplete = has("autocomplete", "search") || search != null,
            noButtons = has("no-buttons") || plain.any { it.startsWith("compact") || it.startsWith("quickcompact") },
            imageMap = has("image-map"),
            likert = has("likert"),
            list = if (has("list-nolabel")) {
                ListPart.BUTTONS
            } else if (has("label")) {
                ListPart.LABELS
            } else {
                null
            },
            map = if (has("placement-map")) {
                MapUse.PLACE
            } else if (has("maps", "map")) {
                MapUse.SHOW
            } else {
                null
            },
            multiline = has("multiline"),
            numbers = has("numbers"),
            url = has("url"),
            thousandsSeparator = has("thousands-sep", "thousand-sep"),
            masked = has("masked"),
            hidden = has("hidden-answer"),
            counter = has("counter"),
            bearing = has("bearing"),
            date = dateStyle(),
            range = rangeStyle(),
            noTicks = has("no-ticks"),
            capture = captureStyle(),
            fieldList = has("field-list"),
            tableList = has("table-list"),
            external = startingWith("ex:"),
            printer = startingWith("printer:"),
            search = search
        )
        return known.copy(others = tokens.filter { it.lowercase() !in used })
    }

    private fun dateStyle(): DateStyle? = when {
        has("year") -> DateStyle.YEAR
        has("month-year") -> DateStyle.MONTH_YEAR
        has("no-calendar") -> DateStyle.SPINNER
        else -> null
    }

    private fun rangeStyle(): RangeStyle? = when {
        has("rating") -> RangeStyle.RATING
        has("picker") -> RangeStyle.PICKER
        has("vertical") -> RangeStyle.VERTICAL
        else -> null
    }

    private fun captureStyle(): CaptureStyle? = when {
        has("annotate") -> CaptureStyle.ANNOTATE
        has("draw") -> CaptureStyle.DRAW
        has("signature") -> CaptureStyle.SIGNATURE
        has("new-front", "front", "selfie") -> CaptureStyle.FRONT
        has("new") -> CaptureStyle.NEW
        else -> null
    }

    companion object {
        private val NONE = Appearance()
        private val CALENDARS = CalendarKind.entries.associateBy { it.name.lowercase().replace('_', '-') }
        private const val ROW = 12

        fun read(text: String): Appearance = if (text.isBlank()) NONE else AppearanceReader(text.trim()).read()

        private fun numberAfter(prefix: String, word: String): Int? = word.removePrefix(prefix)
            .takeIf { word.startsWith(prefix) && it.length in 1..2 }
            ?.toIntOrNull()?.coerceIn(1, ROW)

        private fun columnsOf(word: String): Columns? = when (word) {
            "columns", "horizontal", "compact", "quickcompact" -> Columns.Automatic

            "columns-pack", "horizontal-compact" -> Columns.Packed

            else -> listOf("columns-", "compact-", "quickcompact-")
                .firstNotNullOfOrNull { numberAfter(it, word) }?.let(Columns::Fixed)
        }

        /** Splits on spaces, except inside brackets: `w2 search('fruits', 'matches', 'kind', /data/kind) minimal`. */
        private fun split(text: String): List<String> {
            val parts = ArrayList<String>()
            val part = StringBuilder()
            var depth = 0
            var quote: Char? = null
            for (c in text) {
                when {
                    quote != null -> if (c == quote) quote = null
                    depth > 0 && (c == '"' || c == '\'') -> quote = c
                    c == '(' -> depth++
                    c == ')' -> depth--
                }
                if (depth <= 0 && quote == null && c.isWhitespace()) {
                    if (part.isNotEmpty()) parts.add(part.toString())
                    part.setLength(0)
                } else {
                    part.append(c)
                }
            }
            if (part.isNotEmpty()) parts.add(part.toString())
            return parts
        }
    }
}
