// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.core.text.withDotsApart

/**
 * Matches texts with the patterns of a form (`regex`) in a time that grows evenly with the length of the text.
 *
 * The system's own patterns try one way after another. A pattern such as `(a+)+b` then keeps a phone busy for years,
 * and nothing can stop it on Android. Here all ways are followed at the same time, one character after the other.
 */
internal object Patterns {
    /** Longer ones are refused. No form needs them, and each has to be kept. */
    const val MOST_CHARACTERS = 512
    private const val MOST_KEPT = 200

    private class Known(val program: PatternProgram, val namesDot: Boolean)

    private val known = object : LinkedHashMap<String, Known>(16, 0.75f, true) {
        override fun removeEldestEntry(eldest: Map.Entry<String, Known>): Boolean = size > MOST_KEPT
    }

    /** Why a pattern is refused; null when it is not. */
    fun problem(pattern: String): BadPattern? = try {
        read(pattern)
        null
    } catch (e: BadPattern) {
        e
    }

    /**
     * Whether the whole text fits, as in ODK Collect. For a pattern that names the dot below a letter by itself it may
     * also fit with such letters taken apart (contracts/xform-profile.md, section 3).
     */
    fun fits(text: String, pattern: String, deadline: Deadline): Boolean {
        val read = read(pattern)
        if (read.program.fits(text.codePoints().toArray(), deadline)) return true
        val apart = if (read.namesDot) withDotsApart(text) else text
        return apart != text && read.program.fits(apart.codePoints().toArray(), deadline)
    }

    private fun read(pattern: String): Known {
        if (pattern.length > MOST_CHARACTERS) {
            throw BadPattern("it is longer than $MOST_CHARACTERS characters", isUnsafe = true)
        }
        return known.getOrPut(pattern) { Known(PatternProgram.of(PatternReader(pattern).read()), namesDot(pattern)) }
    }

    /** The signs for the dot below a letter: of Devanagari, Bangla, Gurmukhi and Odia. */
    private const val DOTS = "\u093C\u09BC\u0A3C\u0B3C"
    private val ALL_MARKS = Regex("""\\p(?:M|\{(?:Is)?Mn?\})""")
    private val CODE = Regex("""\\(?:u([0-9A-Fa-f]{4})|x\{([0-9A-Fa-f]{1,6})\})""")
    private val RANGE = Regex("""([\s\S])-([\s\S])""")

    /**
     * Whether a pattern names that dot as a sign of its own: as itself or as its code, within a range such as `[অ-ৎ]`,
     * or with all signs that belong to letters, as `[ক-হ\p{M}]` does. Its author thought of ড় as ড with a dot, while an
     * answer keeps it as one letter.
     */
    fun namesDot(pattern: String): Boolean {
        if (ALL_MARKS.containsMatchIn(pattern)) return true
        val written = CODE.replace(pattern) { code ->
            val number = code.groupValues.drop(1).first(String::isNotEmpty).toInt(radix = 16)
            if (Character.isValidCodePoint(number)) String(Character.toChars(number)) else ""
        }
        val ranges = RANGE.findAll(written).map { it.groupValues[1]..it.groupValues[2] }.toList()
        return DOTS.any { dot -> dot in written || ranges.any { dot.toString() in it } }
    }
}

/** A pattern as steps: each says what it needs and which step comes next. */
internal class PatternProgram private constructor(private val steps: List<Step>, private val first: Int) {
    private sealed interface Step

    private class Take(val one: OneCharacter, val next: Int) : Step

    private class Fork(val next: Int, var other: Int = -1) : Step

    private class Check(val place: PatternPlace, val next: Int) : Step

    private class Look(val program: PatternProgram, val mustFit: Boolean, val next: Int) : Step

    private data object Done : Step

    fun fits(text: IntArray, deadline: Deadline): Boolean = run(text, 0, needsAll = true, deadline)

    /** The steps that can be reached at one place of the text. */
    private class Reached(size: Int) {
        val steps = IntArray(size)
        var count = 0
        private val seen = BooleanArray(size)

        fun add(step: Int): Boolean {
            if (seen[step]) return false
            seen[step] = true
            steps[count++] = step
            return true
        }

        fun clear() {
            for (i in 0 until count) seen[steps[i]] = false
            count = 0
        }
    }

    private fun run(text: IntArray, from: Int, needsAll: Boolean, deadline: Deadline): Boolean {
        var here = Reached(steps.size)
        var there = Reached(steps.size)
        reach(first, text, from, here, deadline)
        for (at in from..text.size) {
            deadline.check()
            if ((!needsAll || at == text.size) &&
                (0 until here.count).any { steps[here.steps[it]] === Done }
            ) {
                return true
            }
            if (at == text.size || here.count == 0) return false
            for (i in 0 until here.count) {
                val step = steps[here.steps[i]]
                if (step is Take && step.one.fits(text[at])) reach(step.next, text, at + 1, there, deadline)
            }
            here.clear()
            here = there.also { there = here }
        }
        return false
    }

    /** Follows the steps that take no character. Without recursion, since a pattern can have thousands of them. */
    private fun reach(start: Int, text: IntArray, at: Int, into: Reached, deadline: Deadline) {
        val open = ArrayDeque<Int>()
        open.addLast(start)
        while (open.isNotEmpty()) {
            val number = open.removeLast()
            if (!into.add(number)) continue
            when (val step = steps[number]) {
                is Fork -> {
                    open.addLast(step.other)
                    open.addLast(step.next)
                }

                is Check -> if (isAt(step.place, text, at)) open.addLast(step.next)

                is Look -> if (step.program.run(text, at, needsAll = false, deadline) == step.mustFit) {
                    open.addLast(step.next)
                }

                is Take, Done -> Unit
            }
        }
    }

    private fun isAt(place: PatternPlace, text: IntArray, at: Int): Boolean = when (place) {
        PatternPlace.START -> at == 0
        PatternPlace.END -> at == text.size || (at == text.size - 1 && text[at] == '\n'.code)
        PatternPlace.WORD_EDGE -> isWord(text, at - 1) != isWord(text, at)
        PatternPlace.NO_WORD_EDGE -> isWord(text, at - 1) == isWord(text, at)
    }

    /** The same characters as `\w`. */
    private fun isWord(text: IntArray, at: Int): Boolean {
        val c = text.getOrNull(at) ?: return false
        return c == ZERO_WIDTH_NON_JOINER || c == ZERO_WIDTH_JOINER || Character.getType(c).toByte() in OF_WORDS
    }

    /** Writes the steps from the last to the first, so that each knows the one after it. */
    private class Writer {
        val steps = ArrayList<Step>()

        fun add(step: Step): Int {
            if (steps.size >= MOST_STEPS) throw BadPattern("its counts are too large", isUnsafe = true)
            steps.add(step)
            return steps.lastIndex
        }

        fun write(part: PatternPart, next: Int): Int = when (part) {
            is PatternPart.One -> add(Take(part.of, next))
            is PatternPart.InOrder -> part.parts.foldRight(next, ::write)
            is PatternPart.Either -> part.parts.map { write(it, next) }.reduceRight { a, b -> add(Fork(a, b)) }
            is PatternPart.At -> add(Check(part.place, next))
            is PatternPart.Ahead -> add(Look(of(part.part), part.mustFit, next))
            is PatternPart.Repeated -> repeated(part, next)
        }

        private fun repeated(part: PatternPart.Repeated, next: Int): Int {
            var after = next
            if (part.most == null) {
                val again = Fork(next)
                after = add(again)
                again.other = write(part.part, after)
            } else {
                repeat(part.most - part.least) { after = add(Fork(write(part.part, after), next)) }
            }
            repeat(part.least) { after = write(part.part, after) }
            return after
        }
    }

    companion object {
        private const val MOST_STEPS = 5000
        private const val ZERO_WIDTH_NON_JOINER = 0x200C
        private const val ZERO_WIDTH_JOINER = 0x200D
        private val OF_WORDS = setOf(
            Character.UPPERCASE_LETTER, Character.LOWERCASE_LETTER, Character.TITLECASE_LETTER,
            Character.MODIFIER_LETTER, Character.OTHER_LETTER, Character.LETTER_NUMBER,
            Character.NON_SPACING_MARK, Character.ENCLOSING_MARK, Character.COMBINING_SPACING_MARK,
            Character.DECIMAL_DIGIT_NUMBER, Character.CONNECTOR_PUNCTUATION
        )

        fun of(pattern: PatternPart): PatternProgram {
            val writer = Writer()
            val first = writer.write(pattern, writer.add(Done))
            return PatternProgram(writer.steps, first)
        }
    }
}
