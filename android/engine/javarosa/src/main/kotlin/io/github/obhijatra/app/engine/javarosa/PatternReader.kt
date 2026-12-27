// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import java.util.regex.Pattern
import java.util.regex.PatternSyntaxException

/** A pattern that this app does not take, with the reason in plain words. */
internal class BadPattern(
    message: String,
    /** It is a pattern, but matching it could take without end. Otherwise it is none, or not one that is known here. */
    val isUnsafe: Boolean = false
) : Exception(message)

/** One character of a text, as a pattern describes it. */
internal fun interface OneCharacter {
    fun fits(character: Int): Boolean
}

/** A pattern (`regex`) taken apart. */
internal sealed interface PatternPart {
    data class One(val of: OneCharacter) : PatternPart

    data class InOrder(val parts: List<PatternPart>) : PatternPart

    data class Either(val parts: List<PatternPart>) : PatternPart

    /** [most] is null without a limit. */
    data class Repeated(val part: PatternPart, val least: Int, val most: Int?) : PatternPart

    data class At(val place: PatternPlace) : PatternPart

    /** What must, or must not, follow here. */
    data class Ahead(val part: PatternPart, val mustFit: Boolean) : PatternPart
}

internal enum class PatternPlace { START, END, WORD_EDGE, NO_WORD_EDGE }

/** Reads a pattern as `java.util.regex` does, except for what cannot be matched without going back and forth. */
internal class PatternReader(private val pattern: String) {
    private var at = 0
    private var flags = 0

    fun read(): PatternPart {
        if (pattern.startsWith("(?i)")) {
            flags = Pattern.CASE_INSENSITIVE or Pattern.UNICODE_CASE
            at = 4
        }
        val whole = either()
        if (at < pattern.length) throw BadPattern("a bracket is closed that was not opened")
        return whole
    }

    private val next: Char? get() = pattern.getOrNull(at)

    private fun take(): Char = next?.also { at++ } ?: throw BadPattern("it ends too early")

    private fun skip(text: String): Boolean {
        val isNext = pattern.startsWith(text, at)
        if (isNext) at += text.length
        return isNext
    }

    private fun either(): PatternPart {
        val parts = mutableListOf(inOrder())
        while (skip("|")) parts.add(inOrder())
        return parts.singleOrNull() ?: PatternPart.Either(parts)
    }

    private fun inOrder(): PatternPart {
        val parts = ArrayList<PatternPart>()
        while (next != null && next != '|' && next != ')') parts.add(repeated())
        return parts.singleOrNull() ?: PatternPart.InOrder(parts)
    }

    private fun repeated(): PatternPart {
        var part = one()
        while (true) {
            val (least, most) = count() ?: return part
            if (skip("+")) throw BadPattern("a repeat that gives nothing back", isUnsafe = true)
            // Taking as little as possible makes no difference when the whole text has to fit.
            skip("?")
            part = PatternPart.Repeated(part, least, most)
        }
    }

    private fun count(): Pair<Int, Int?>? = when {
        skip("*") -> 0 to null
        skip("+") -> 1 to null
        skip("?") -> 0 to 1
        next == '{' -> counted()
        else -> null
    }

    private fun counted(): Pair<Int, Int?> {
        val found = COUNT.matchAt(pattern, at) ?: throw BadPattern("a count that cannot be read")
        at = found.range.last + 1
        val (least, comma, most) = found.destructured
        val from = least.toInt()
        val to = if (comma.isEmpty()) from else most.toIntOrNull()
        if (to != null && to < from) throw BadPattern("a count that cannot be read")
        return from to to
    }

    private fun one(): PatternPart = when (val c = take()) {
        '(' -> bracket()
        '[' -> described(at - 1, endOfClass())
        '\\' -> escaped()
        '.' -> PatternPart.One { it !in LINE_ENDS }
        '^' -> PatternPart.At(PatternPlace.START)
        '$' -> PatternPart.At(PatternPlace.END)
        '*', '+', '?', '{' -> throw BadPattern("a repeat of nothing")
        else -> literal(if (c.isHighSurrogate()) Character.toCodePoint(c, take()) else c.code)
    }

    private fun bracket(): PatternPart {
        val mustFit = if (skip("?=")) {
            true
        } else if (skip("?!")) {
            false
        } else {
            null
        }
        if (mustFit == null && !skip("?:") && next == '?') {
            val name = NAMED.matchAt(pattern, at)
                ?: throw BadPattern("a bracket with a meaning of its own", isUnsafe = LOOKS_BACK.matchesAt(pattern, at))
            at = name.range.last + 1
        }
        val inside = either()
        if (!skip(")")) throw BadPattern("a bracket is not closed")
        return if (mustFit == null) inside else PatternPart.Ahead(inside, mustFit)
    }

    private fun literal(character: Int): PatternPart =
        if (flags == 0) PatternPart.One { it == character } else described(Pattern.quote(textOf(character)))

    /** `[a-z]` means what it means in the system's own patterns. */
    private fun described(from: Int, to: Int): PatternPart = described(spelledOut(pattern.substring(from, to)))

    /**
     * `\d`, `\w` and `\s` with their characters: those of every script, as in ODK's own app on Android and in the
     * browser app. Java elsewhere would take the Latin ones only. A dash beside them stands for itself, as in
     * `[\w-.]`, because nothing can go from all letters to a full stop.
     */
    private fun spelledOut(description: String): String = SETS.replace(description) { found ->
        val (dash, set, dashes) = found.destructured
        if (set.isEmpty()) return@replace found.value
        val characters = SPELLED_OUT[set.lowercase()]
        val said = when {
            characters == null -> "\\$set"
            set[0].isUpperCase() -> "[^$characters]"
            description.startsWith('[') -> characters
            else -> "[$characters]"
        }
        dash.replace("-", "\\-") + said + dashes.replace("-", "\\-")
    }

    private fun described(text: String): PatternPart {
        val compiled = try {
            Pattern.compile(MarkNames.shortened(text), flags)
        } catch (e: PatternSyntaxException) {
            throw BadPattern(e.description)
        }
        return PatternPart.One(Described(compiled))
    }

    private fun endOfClass(): Int {
        skip("^")
        // As the first character this bracket stands for itself.
        skip("]")
        var depth = 1
        while (depth > 0) {
            when (take()) {
                '\\' -> take()
                '[' -> depth++
                ']' -> depth--
            }
        }
        return at
    }

    private fun escaped(): PatternPart {
        val start = at - 1
        return when (val c = take()) {
            'b' -> PatternPart.At(PatternPlace.WORD_EDGE)

            'B' -> PatternPart.At(PatternPlace.NO_WORD_EDGE)

            'A' -> PatternPart.At(PatternPlace.START)

            'z', 'Z' -> PatternPart.At(PatternPlace.END)

            'x', 'u' -> {
                val all = LONG_ESCAPE.matchAt(pattern, start) ?: throw BadPattern("\\$c")
                at = all.range.last + 1
                described(start, at)
            }

            'p', 'P' -> {
                if (take() == '{') at = pattern.indexOf('}', at) + 1
                if (at == 0) throw BadPattern("\\$c")
                described(start, at)
            }

            in SHORT_ESCAPES -> described(start, at)

            // `\1` and `\k<name>` stand for what a bracket has matched.
            else -> if (c.isLetterOrDigit()) {
                throw BadPattern("\\$c", isUnsafe = c.isDigit() || c == 'k')
            } else {
                literal(c.code)
            }
        }
    }

    private class Described(private val pattern: Pattern) : OneCharacter {
        private val known = HashMap<Int, Boolean>()

        override fun fits(character: Int): Boolean =
            known.getOrPut(character) { pattern.matcher(textOf(character)).matches() }
    }

    private companion object {
        fun textOf(character: Int): String = String(Character.toChars(character))

        /** Android, unlike Java elsewhere, takes no `}` on its own: the last one must keep its backslash. */
        val COUNT = Regex("""\{(\d{1,4})(,?)(\d{0,4})\}""")
        val NAMED = Regex("""\?<[A-Za-z][A-Za-z0-9]*>""")
        val LOOKS_BACK = Regex("""\?(?:<[=!]|>)""")
        val LONG_ESCAPE = Regex("""\\(?:x[0-9A-Fa-f]{2}|u[0-9A-Fa-f]{4}|x\{[0-9A-Fa-f]{1,6}\})""")
        const val SHORT_ESCAPES = "dDwWsShHvtnrfae"

        /** What stands for many characters, with the dashes beside it; or any other character with a backslash. */
        val SETS = Regex("""(-?)\\([dDwWsShHvVpP])(-*)|\\.""", RegexOption.DOT_MATCHES_ALL)
        val SPELLED_OUT = mapOf(
            "d" to """\p{Nd}""",
            "w" to """\p{L}\p{Nl}\p{M}\p{Nd}\p{Pc}\u200C\u200D""",
            "s" to """\t\n\x0B\f\r\x85\p{Z}"""
        )
        val LINE_ENDS = setOf('\n'.code, '\r'.code, 0x85, 0x2028, 0x2029)
    }
}
