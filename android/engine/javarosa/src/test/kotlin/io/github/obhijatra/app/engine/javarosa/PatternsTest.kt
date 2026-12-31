// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import java.util.concurrent.TimeUnit
import java.util.regex.Pattern
import kotlin.random.Random
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test

/** The patterns of `regex(…)`: they mean what they mean elsewhere, and none can keep a phone busy. */
class PatternsTest {
    private fun fits(text: String, pattern: String): Boolean =
        Patterns.fits(text, pattern, Deadline().also { it.startStep(isWholeForm = false) })

    @Test
    fun patternsFromFormsMeanWhatTheyMeanInJava() {
        for (pattern in PATTERNS) {
            assertNull(pattern, Patterns.problem(pattern))
            val java = Pattern.compile(pattern, Pattern.UNICODE_CHARACTER_CLASS)
            for (text in TEXTS) {
                assertEquals("\"$text\" and $pattern", java.matcher(text).matches(), fits(text, pattern))
            }
        }
    }

    /**
     * Thousands of made-up patterns and texts; the seed is fixed, so that a failure can be repeated. Brackets have no
     * counts here, such as `(…){2}`: Java 21 misses some texts that fit those, which JavaScript and Python find.
     */
    @Test
    fun madeUpPatternsMeanWhatTheyMeanInJava() {
        compare(ANY_NUMBER) { pattern, text ->
            Pattern.compile(pattern, Pattern.UNICODE_CHARACTER_CLASS).matcher(text).matches()
        }
    }

    /** With counts too, against the plainest way to say what a pattern means. */
    @Test
    fun madeUpPatternsWithCountsMeanWhatTheySay() {
        compare(COUNTS) { pattern, text ->
            text.codePoints().toArray().let { it.size in endsOf(PatternReader(pattern).read(), it, 0) }
        }
    }

    private fun compare(countsOfBrackets: List<String>, isExpected: (String, String) -> Boolean) {
        val chance = Random(20_261_226)
        val patterns = generateSequence { madeUp(chance, depth = 3, countsOfBrackets) }
        for (pattern in patterns.filter { it.length <= Patterns.MOST_CHARACTERS }.take(1_500)) {
            repeat(8) {
                val text = (0 until chance.nextInt(9)).joinToString("") { LETTERS.random(chance) }
                assertEquals("\"$text\" and $pattern", isExpected(pattern, text), fits(text, pattern))
            }
        }
    }

    private fun madeUp(chance: Random, depth: Int, countsOfBrackets: List<String>): String {
        fun inside() = madeUp(chance, depth - 1, countsOfBrackets)
        return (0..chance.nextInt(4)).joinToString("") {
            when (if (depth == 0) 0 else chance.nextInt(6)) {
                1 -> "(${inside()}|${inside()})" + countsOfBrackets.random(chance)
                2 -> "(?:${inside()})" + countsOfBrackets.random(chance)
                3 -> listOf("(?=", "(?!").random(chance) + inside() + ")"
                4 -> PLACES.random(chance)
                else -> PARTS.random(chance) + COUNTS.random(chance)
            }
        }
    }

    /** Every place where [part] can end when it begins at [from]. */
    private fun endsOf(part: PatternPart, text: IntArray, from: Int): Set<Int> = when (part) {
        is PatternPart.One -> if (from < text.size && part.of.fits(text[from])) setOf(from + 1) else emptySet()

        is PatternPart.InOrder -> part.parts.fold(setOf(from)) { ends, next -> endsAfter(ends, next, text) }

        is PatternPart.Either -> part.parts.flatMapTo(HashSet()) { endsOf(it, text, from) }

        is PatternPart.Ahead -> if (endsOf(part.part, text, from).isNotEmpty() ==
            part.mustFit
        ) {
            setOf(from)
        } else {
            emptySet()
        }

        is PatternPart.At -> if (isAt(part.place, text, from)) setOf(from) else emptySet()

        is PatternPart.Repeated -> {
            var ends = (0 until part.least).fold(setOf(from)) { ends, _ -> endsAfter(ends, part.part, text) }
            // Once for each character is enough: a round that takes none changes nothing.
            val more = part.most?.let { it - part.least } ?: (text.size + 1)
            repeat(more) { ends = ends + endsAfter(ends, part.part, text) }
            ends
        }
    }

    private fun endsAfter(starts: Set<Int>, part: PatternPart, text: IntArray): Set<Int> =
        starts.flatMapTo(HashSet()) { endsOf(part, text, it) }

    private fun isAt(place: PatternPlace, text: IntArray, at: Int): Boolean {
        fun isWord(i: Int) = i in text.indices && String(Character.toChars(text[i])).matches(Regex("(?U)\\w"))
        return when (place) {
            PatternPlace.START -> at == 0
            PatternPlace.END -> at == text.size || (at == text.size - 1 && text[at] == '\n'.code)
            PatternPlace.WORD_EDGE -> isWord(at - 1) != isWord(at)
            PatternPlace.NO_WORD_EDGE -> isWord(at - 1) == isWord(at)
        }
    }

    /** The same patterns as in the tests of the browser app. */
    @Test
    fun onlyAPatternThatNamesTheDotBelowALetterGetsASecondTry() {
        val expected = mapOf(
            "[ক-হ\u09BCা-ৌ ]+" to true,
            "[ক-হ\\u09BC]+" to true,
            "[ক-হ\\x{09BC}]+" to true,
            "[অ-ৎ ]+" to true,
            "[\\x{985}-\\x{9CE}]+" to true,
            "[ऄ-ह\u093C]+" to true,
            "[ऄ-ॏ]+" to true,
            "^(?:[ক-হ]\\p{M}*)+$" to true,
            "[ক-হ\\p{IsMn}\\p{Mc}]+" to true,
            "[ক-হ\\pM]+" to true,
            "[ক-হ\\p{Mc}]+" to false,
            "[ক-হা-ৌ ]+" to false,
            "[ক-হ\u09DC-\u09DFা-ৌ ]+" to false,
            "\\p{L}{3}-[a-z0-9]+" to false,
            "[ক-হ\\p{Mark}]+" to true,
            "[ক-হ\\p{gc=Mn}\\p{Mc}]+" to true,
            "[ক-হ\\p{Nonspacing_Mark}]+" to true,
            "[ক-হ\\P{M}]+" to false
        )
        for ((pattern, isNamed) in expected) assertEquals(pattern, isNamed, Patterns.namesDot(pattern))
    }

    /** Android takes these names as they come. Java, which runs this test, knows none but the first two. */
    @Test
    fun allSignsOfLettersCanBeAskedForByEachOfTheirNames() {
        val para = "\u09AA\u09BE\u09DC\u09BE"
        val all = listOf(
            "gc=M", "General_Category=Mn", "Mark", "mark", "IsMark", "gc=Mark", "General_Category=Mark",
            "Nonspacing_Mark", "nonspacing mark", "gc=Nonspacing_Mark", "general category = Nonspacing-Mark", "mn"
        )
        for (name in all) {
            assertTrue(name, Patterns.namesDot("[ক-হা-ৌ\\p{$name}]+"))
            assertTrue(name, fits(para, "[ক-হা-ৌ\\p{$name}]+"))
            assertTrue("$name outside a class", fits(para, "পা(?:ড\\p{$name})\u09BE"))
            assertTrue("anything but $name", fits(para.take(1), "\\P{$name}"))
        }
        for (name in listOf("Mc", "gc=Mc", "L", "gc=Lu", "IsBengali")) {
            assertEquals(name, false, Patterns.namesDot("[ক-হ\\p{$name}]+"))
        }
    }

    @Test
    fun aLetterWithItsDotFitsEitherWayWhereAPatternNamesTheDot() {
        val para = "\u09AA\u09BE\u09DC\u09BE"
        val dot = "\u09BC"
        for (named in listOf(dot, "\\u09BC", "\\x{9BC}", "\\p{M}", "\\p{Mn}")) {
            assertTrue(named, fits(para, "[ক-হা-ৌ$named]+"))
        }
        assertTrue("outside a class", fits(para, "পাড\\x{09BC}া"))
        assertTrue("as one letter", fits(para, "[ক-হ\u09DC-\u09DFা-ৌ]+"))
        assertEquals("a pattern without it", false, fits(para, "[ক-হা-ৌ]+"))
        assertEquals("nor with one more sign than there are letters", false, fits(para, ".{5}"))
        assertEquals("nor by counting", false, fits(para, "[ক-হ$dotা-ৌ]{4}"))
        assertTrue("two signs for the letter", fits(para, "[ক-হ$dotা-ৌ]{5}"))
    }

    @Test
    fun aPatternThatTakesOthersYearsIsQuick() {
        val text = "a".repeat(5_000)
        val started = System.nanoTime()
        for (pattern in listOf("(a+)+b", "(a|aa)+b", "(a*)*b", "(a|a?)+b", "(.*)*x", "([a-z]+)*[0-9]")) {
            assertEquals(pattern, false, fits(text, pattern))
        }
        val seconds = TimeUnit.NANOSECONDS.toSeconds(System.nanoTime() - started)
        assertTrue("It took $seconds s", seconds < 20)
    }

    /** As in ODK's own app on Android and in the browser app; conformance/differences.md has the rule. */
    @Test
    fun lettersDigitsAndSpacesAreThoseOfEveryScript() {
        assertTrue(fits("01712345678", """^01\d{9}$"""))
        assertTrue(fits("০১৭১২৩৪৫৬৭৮", """^\d{11}$"""))
        assertEquals(false, fits("০১৭১২৩৪৫৬৭৮", "^[0-9]{11}$"))
        assertEquals(false, fits("০১৭", """^\D+$"""))
        assertTrue(fits("রহিমা_1-আ", """[\w-]+"""))
        assertTrue(fits("ক খ", """[^\s\d]+\s[^\s\d]+"""))
        assertTrue(fits("ক\u00A0খ", """\w\s\w"""))
        assertTrue(fits("মা গো", """\bমা\b.*"""))
        assertEquals(false, fits("মামা", """\bমা\b.*"""))
    }

    /** Many forms have the first one for e-mail addresses. */
    @Test
    fun aDashBesideLettersOrDigitsStandsForItself() {
        val address = """^[\w-\.]+@([\w-]+\.)+[\w-]{2,4}$"""
        assertTrue(fits("mina.ali-7@post-1.example.org", address))
        assertEquals(false, fits("mina+ali@example.org", address))
        assertEquals(false, fits("mina.ali@example", address))
        for (pattern in listOf("""[+-\w]+""", """[\w-+]+""", """[\w--+]+""", """[-\w+]+""", """[\d-\w+]+""")) {
            assertNull(pattern, Patterns.problem(pattern))
            for (text in listOf("a-b", "+7", "মা-1", "_")) assertTrue("$text and $pattern", fits(text, pattern))
            for (text in listOf(",", ".", "/", " ")) assertEquals("$text and $pattern", false, fits(text, pattern))
        }
        assertTrue(fits("ক/2-", """[\d-/\D]+"""))
        assertEquals(false, fits("1.2", """[\d-/]+"""))
        assertTrue(fits(",\\", """[+--\\]+"""))
    }

    @Test
    fun whatCannotBeMatchedInOneGoIsRefused() {
        val refused =
            listOf("""(a)\1""", "(?<=a)b", "(?<!a)b", "a++b", "(?>a+)b", "a{2000}{2000}", "(a", "a)", "[a", "*a", "\\")
        for (pattern in refused) assertNotNull(pattern, Patterns.problem(pattern))
        assertNotNull(Patterns.problem("a".repeat(Patterns.MOST_CHARACTERS + 1)))
    }

    @Test
    fun aPatternThatIsNoneIsToldFromOneThatCouldTakeForEver() {
        val none = listOf("[0-9{11}", "(a", "a)", "[a", "*a", "\\", "a{3,1}", """\y""", "a(?i)b", """\p{Nothing}""")
        for (pattern in none) assertEquals(pattern, false, Patterns.problem(pattern)?.isUnsafe)
        val endless = listOf(
            """(a)\1""",
            """(?<x>a)\k<x>""",
            "(?<=a)b",
            "(?<!a)b",
            "a++b",
            "(?>a+)b",
            "a{2000}{2000}",
            "a".repeat(Patterns.MOST_CHARACTERS + 1)
        )
        for (pattern in endless) assertEquals(pattern, true, Patterns.problem(pattern)?.isUnsafe)
    }

    @Test
    fun aDeadlineEndsAPattern() {
        var now = 0L
        val deadline = Deadline { now }
        deadline.startStep(isWholeForm = false)
        now = TimeUnit.SECONDS.toNanos(6)
        try {
            Patterns.fits("a", "a", deadline)
            fail("The pattern must end.")
        } catch (e: RuleTooSlow) {
            assertTrue(e.isTooSlow)
        }
    }

    private companion object {
        val PATTERNS = listOf(
            "^[0-9]{11}$", "[A-Z]{2}-[0-9]{4}", """^\d+(\.\d{1,2})?$""", """^[^@\s]+@[^@\s]+\.[a-z]{2,}$""",
            "(?i)yes|no", "^(01)[3-9][0-9]{8}$", """[\p{L} .'-]+""", """\p{IsBengali}+""", """^(?!0+$)\d{4}$""",
            """^(?=.*\d)(?=.*[a-z]).{4,8}$""", """\bab\b.*""", """.*\Bb""", "[ঀ-৿ ]+", """[a-z&&[^aeiou]]+""",
            """\x41\u0042""", """[\x41-\x43]+""", "[]a]+", "[^]a]+", """[\[\]]+""", "a{0}b", "a{2,}", "a{1,3}?b",
            """(?<code>[a-z])[0-9]""", """\.\*\\""", """[\d\-/]+""", """\S+\s\S+""", """[\s\S]*""", "", "|a", ".+",
            "😀+", """\t|\n""", """[^\w]+""", "^$", "a|b|", """\W\D"""
        )
        val TEXTS = listOf(
            "", "a", "b", "ab", "ba", "aaa", "aab", "xb", "AB", "AB-1234", "01712345678", "12.50", "12.", "0000",
            "0420", "a@b.org", "yes", "YES", "No", "pass1", "রহিমা", "Mina D'Cruz", "।", "[]", "]", "bcd", "q7", ".*\\",
            "12-3/4", "a b", " ", "\n", "a\n", "\t", "😀😀", "--", "- ", "ab cd", "é"
        )
        val LETTERS = listOf("a", "b", "c", "1", " ", "_", "ক", "\n")
        val PARTS = listOf("a", "b", "[ab]", "[^a]", ".", """\d""", """\w""", """\s""", "1", "[a-c1]", "ক")
        val PLACES = listOf("^", "$", """\b""", """\B""")
        val ANY_NUMBER = listOf("", "", "", "*", "+", "?", "*?", "+?")
        val COUNTS = listOf("", "", "", "*", "+", "?", "{2}", "{1,3}", "{0,2}", "*?", "+?")
    }
}
