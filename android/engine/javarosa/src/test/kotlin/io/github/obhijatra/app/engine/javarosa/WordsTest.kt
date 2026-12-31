// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.Language
import io.github.obhijatra.app.engine.api.Mark
import io.github.obhijatra.app.engine.api.Media
import io.github.obhijatra.app.engine.api.TextNode
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** Words of a form are safe pieces of text, with the names of files beside them. */
class WordsTest {
    private fun nodes(words: String): List<TextNode> =
        Markdown.text(listOf(Markdown.Part(words, isValue = false))).nodes

    @Test
    fun aLabelHasItsFormattingValuesAndPictures() = runBlocking<Unit> {
        val model = """
            <itext><translation lang="English (en)"><text id="name:label">
            <value>**Name** of <output value="/data/name"/></value>
            <value form="image">jr://images/small.png</value>
            <value form="big-image">jr://images/large.png</value>
            <value form="audio">jr://audio/name.mp3</value></text>
            <text id="group:label"><value>About &lt;b&gt;you&lt;/b&gt;</value></text></translation></itext>
        """.trimIndent()
        val question = "<input ref=\"/data/name\"><label ref=\"jr:itext('name:label')\"/>" +
            "<hint>Press [here](javascript:alert(1)) or [there](https://example.org/a)</hint></input>"
        val body = "<group><label ref=\"jr:itext('group:label')\"/>$question</group>"
        val form = SmallForm.load(SmallForm.xml("<name/>", body, model = model))
        assertEquals(listOf(Language("English (en)", "en", isDefault = true)), form.languages)
        form.open().use { session ->
            session.answer("name", Answer.Text("<img src=x onerror=alert(1)> *A*"))
            val name = session.question("name")
            val strong = TextNode.Marked(Mark.STRONG, listOf(TextNode.Words("Name")))
            // What the person typed is shown as it is, whatever signs are in it.
            val typed = TextNode.Words(" of <img src=x onerror=alert(1)> *A*")
            assertEquals(listOf(strong, typed), name.label?.nodes)
            assertTrue("javascript" !in name.hint?.nodes.toString())
            val there = TextNode.Link("https://example.org/a", listOf(TextNode.Words("there")))
            assertTrue(there in name.hint?.nodes.orEmpty())
            assertEquals(Media("small.png", "large.png", "name.mp3"), name.media)
            // Tags written as text are formatting too, as in ODK's own app: forms from spreadsheets have them so.
            val group = listOf(TextNode.Words("About "), TextNode.Marked(Mark.STRONG, listOf(TextNode.Words("you"))))
            assertEquals(group, session.outline().first().label?.nodes)
        }
    }

    @Test
    fun headingsLoseTheSignsAroundThem() {
        val title = listOf(TextNode.Words("Title"))
        assertEquals(listOf(TextNode.Heading(2, title)), nodes("## Title ##  "))
        assertEquals(listOf(TextNode.Heading(1, title)), nodes("# Title"))
        assertEquals("#1 of 2", Markdown.text(listOf(Markdown.Part("#1 of 2", isValue = false))).plain)
    }

    /** Interviewers find their way by the numbers that stand on paper and in the training manual. */
    @Test
    fun numbersStayAsTheFormHasThem() {
        val written = listOf(
            "7. How many people live here?",
            "12) Age",
            "১২. বয়স",
            "7. What do you grow?\n1. rice\n2. jute",
            "3. First\n4. Second",
            "10. Count everybody.\n\nAlso children."
        )
        for (words in written) {
            val text = Markdown.text(listOf(Markdown.Part(words, isValue = false)))
            assertEquals(words.replace("\n\n", "\n"), text.plain)
            assertEquals("what is on the screen", text.plain, Markdown.plainOf(text.nodes))
        }
        val bold = TextNode.Marked(Mark.STRONG, listOf(TextNode.Words("head")))
        assertEquals(listOf(TextNode.Words("2. Name of the "), bold), nodes("2. Name of the **head**"))
        val crops = listOf("rice", "jute").map { TextNode.Item(listOf(TextNode.Words(it))) }
        val question = TextNode.Paragraph(null, listOf(TextNode.Words("8. Which?")))
        assertEquals(listOf(question, TextNode.Listing(crops)), nodes("8. Which?\n- rice\n- jute"))
    }

    @Test
    fun noWordsTakeLongToRead() {
        val started = System.nanoTime()
        val pieces = listOf(
            "*", "*a ", "_a", "**a", "[", "[a](", "[a](b", "<", "<b>", "<span style=\"", "<p", "`", "\\", "&", "&amp",
            "# ", "#", " ", "- ", "1. ", "\n", "</", "* _", "[](", "<b><u>", "!["
        )
        for (piece in pieces) {
            for (start in listOf("*", "# ")) nodes(start + piece.repeat(40_000 / piece.length) + "x")
        }
        val seconds = TimeUnit.NANOSECONDS.toSeconds(System.nanoTime() - started)
        assertTrue("It took $seconds s", seconds < 20)
    }
}
