// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

/** How the tables in docs/security are read and compared. */
class ReviewedListTest {
    private val list = ReviewedList.REQUESTS

    @Test
    fun aRowThatIsPrintedCanBeCopiedIn() {
        val key = "uses-permission | android.permission.CAMERA | maxSdkVersion=28"
        val printed = list.paste(key, "android/app", "debug")
        assertEquals("| android/app | debug | $key | ? | ? |", printed)
        // As it is, it says nothing about why.
        assertError(5, page(printed), "nothing is said under Brought by")
        val row = list.read(page(printed.replace("?", "Made up."))).single()
        assertEquals(ReviewedList.Row("android/app", setOf("debug"), key, 5), row)
    }

    @Test
    fun aRowCountsForItsModuleAndItsBuildTypes() {
        val rows =
            list.read(page(row("A", types = "all"), row("B", types = "debug, shrunk"), row("C", module = "other")))

        fun names(module: String, type: String) = rows.filter { it.isFor(module, type) }.map { it.key[18] }

        assertEquals(listOf('A', 'B'), names("android/app", "debug"))
        assertEquals(listOf('A', 'B'), names("android/app", "shrunk"))
        assertEquals(listOf('A'), names("android/app", "release"))
        assertEquals(listOf('C'), names("other", "debug"))
    }

    @Test
    fun oneMoreAndOneLessAreBothFound() {
        val rows = list.read(page(row("A"), row("B"), row("C", types = "release")))
        val problems =
            list.compare(listOf("uses-permission | A | -", "uses-permission | X | -"), rows, "android/app", "debug")
        assertEquals(
            listOf(
                "not in docs/security/permissions.md: | android/app | debug | uses-permission | X | - | ? | ? |",
                "not in the merged manifest, but in line 6 of docs/security/permissions.md: uses-permission | B | -"
            ),
            problems
        )
        assertEquals(emptyList<String>(), list.compare(rows.take(2).map { it.key }, rows, "android/app", "debug"))
    }

    @Test
    fun aPageThatIsNotInOrderIsRefusedWithItsLine() {
        assertError(1, "# No table\n", "there has to be one table with the columns Module, Build types, Element")
        assertError(1, page(row("A")) + page(row("B")), "there has to be one table")
        assertError(4, "Words.\n\n$HEAD\n${row("A")}\n", "the line |---|---| has to follow")
        assertError(4, "Words.\n\n$HEAD", "the line |---|---| has to follow")
        assertError(5, page("| android/app | all | uses-permission | A | - | Us |"), "6 cells, not 7")
        assertError(5, page("| android/app | all | uses-permission | A | - | Us | Made up."), "0 cells, not 7")
        assertError(6, page(row("A"), row("B", why = "")), "nothing is said under Why")
        for (sign in listOf("<b>", "\\", "&amp;")) {
            assertError(5, page(row("A", why = "Made $sign up.")), "may not stand in a row")
        }
    }

    @Test
    fun theSameTwiceIsRefused() {
        assertError(6, page(row("A"), row("A", why = "Another reason.")), "says the same as line 5")
        assertError(6, page(row("A"), row("A", types = "debug")), "says the same as line 5")
        assertError(
            7,
            page(row("A", types = "release"), row("A", types = "debug"), row("A")),
            "says the same as line 5"
        )
        val apart = listOf(row("A", types = "release"), row("A", types = "debug"), row("A", module = "other"))
        assertEquals(3, list.read(page(*apart.toTypedArray())).size)
    }

    @Test
    fun aValueIsWrittenInExactlyOneWayThatEverybodySees() {
        assertEquals("a%7Cb%20c", ListCell.value("a|b c"))
        assertEquals("%2D", ListCell.value("-"))
        assertEquals("%25%3B%2C%60%5C%3C%3E%26%0A", ListCell.value("%;,`\\<>&\n"))
        assertEquals("%E0%A6%A1", ListCell.value("ড"))
        // Two texts that look the same on a page: the second has a space of no width.
        assertEquals("CAMERA", ListCell.value("CAMERA"))
        assertEquals("CAME%E2%80%8BRA", ListCell.value("CAME\u200BRA"))
        assertEquals("-", ListCell.values(emptyList()))
        assertEquals("a, b", ListCell.values(listOf("b", "a", "b")))
        assertEquals("a=1 b=%20", ListCell.attributes(listOf("b" to " ", "a" to "1")))
    }

    @Test
    fun theReviewedPagesCanBeRead() {
        for (list in ReviewedList.entries) {
            // Gradle runs these tests in android/build-logic.
            val rows = list.read(File("../../${list.path}").readText())
            assertTrue(list.path, rows.isNotEmpty())
            assertEquals(list.path, setOf("android/app"), rows.map { it.module }.toSet())
        }
    }

    private fun assertError(line: Int, page: String, words: String) {
        val error = assertThrows(IllegalArgumentException::class.java) { list.read(page) }
        val message = error.message.orEmpty()
        assertTrue(
            "expected line $line and \"$words\" in: $message",
            message.startsWith("line $line: ") && words in message
        )
    }

    /** The first row is in line 5. */
    private fun page(vararg rows: String): String =
        (listOf("Words.", "", HEAD, "|---|---|---|---|---|---|---|") + rows).joinToString("\n") + "\n\nMore words.\n"

    private fun row(name: String, module: String = "android/app", types: String = "all", why: String = "Made up.") =
        "| $module | $types | uses-permission | $name | - | Us | $why |"

    private companion object {
        const val HEAD = "| Module | Build types | Element | Name | Limits | Brought by | Why |"
    }
}
