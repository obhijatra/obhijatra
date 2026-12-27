// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.isSelectable
import androidx.compose.ui.test.isToggleable
import androidx.compose.ui.test.onFirst
import androidx.compose.ui.test.performClick
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.engine.api.Answer
import org.junit.Assert.assertEquals
import org.junit.Test
import org.robolectric.annotation.Config

/** Lists come from files that people keep: a value can stand in them twice, and can be any word. */
@Config(sdk = [36])
internal class SameChoicesTest : FormTest() {
    /** House numbers, of which [twice] was given to two houses. */
    private fun houses(many: Int, twice: Int) = (1..many).flatMap { n ->
        List(if (n == twice) 2 else 1) { Triple("$n", "House $n", "বাড়ি $n") }
    }.toTypedArray()

    private fun asked(choices: Array<Triple<String, String, String>>, tag: String = "select1", looks: String? = null) =
        TestForm("Houses").choose("house", "Which house?", "কোন বাড়ি?", *choices, tag = tag, appearance = looks)

    private fun Walk.rows(name: String) = ui.onAllNodes(hasText(name) and (isSelectable() or isToggleable()))

    private fun Walk.choose(name: String) {
        sees(name)
        rows(name).onFirst().performClick()
        settle()
    }

    @Test
    fun `a list on the page shows both rows of a value, and either can be chosen`() =
        show(open(asked(houses(30, twice = 3)))) {
            sees("House 3")
            assertEquals(2, rows("House 3").fetchSemanticsNodes().size)
            choose("House 3")
            assertEquals(Answer.One("3"), state.view.page!!.questions.single().answer)
            // 3 twice, 13, 23 and 30.
            search("House 3", left = 5)
            sees("House 30")
        }

    @Test
    fun `also far down in the list`() = show(open(asked(houses(60, twice = 50)))) {
        choose("House 50")
        sees("House 60")
    }

    @Test
    fun `a box that opens the list shows both too`() = show(open(asked(houses(30, twice = 3), looks = "minimal"))) {
        openList("Which house?")
        sees("House 3")
        assertEquals(2, rows("House 3").fetchSemanticsNodes().size)
    }

    @Test
    fun `two people of a household can have the same name`() {
        val people = "<itemset nodeset=\"/data/person\"><value ref=\"name\"/><label ref=\"name\"/></itemset>"
        val form = TestForm("Household")
            .repeat("person", "Person", "ব্যক্তি", count = "2", appearance = "field-list") {
                ask("name", "What is the name?", "নাম কী?")
            }
            .ask("head", "Who is the head?", "প্রধান কে?", tag = "select1", appearance = "minimal", inside = people)
        show(open(form)) {
            for (entry in listOf("/data/person[1]", "/data/person[2]")) {
                goTo("$entry/name")
                type("Rahim")
            }
            goTo("head")
            openList("Who is the head?")
            assertEquals(2, rows("Rahim").fetchSemanticsNodes().size)
            choose("Rahim")
            later(500)
            assertEquals(Answer.One("Rahim"), state.view.page!!.questions.single().answer)
        }
    }

    @Test
    fun `a value may be any word, also those that the app uses itself`() {
        val words = listOf("search", "chosen", "none", "above").map { Triple(it, "Called $it", "নাম $it") }
        val many = houses(30, twice = 3) + words
        for (looks in listOf("minimal", null)) {
            show(open(asked(many, tag = "select", looks = looks))) {
                if (looks != null) openList("Which house?")
                for ((_, name) in words) choose(name)
                val answer = state.view.page!!.questions.single().answer
                assertEquals(Answer.Several(words.map { it.first }), answer)
                sees(R.string.fill_chosen)
            }
        }
    }
}
