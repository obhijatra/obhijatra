// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.ui.test.assertIsNotSelected
import androidx.compose.ui.test.assertIsOn
import androidx.compose.ui.test.assertIsSelected
import androidx.compose.ui.test.hasClickAction
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.isSelectable
import androidx.compose.ui.test.isToggleable
import androidx.compose.ui.test.performClick
import io.github.obhijatra.app.core.designsystem.DsScreen
import io.github.obhijatra.app.core.designsystem.DsTopBar
import io.github.obhijatra.app.core.designsystem.Leave
import io.github.obhijatra.app.core.designsystem.testing.Look
import io.github.obhijatra.app.core.designsystem.testing.showIn
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.Draft
import io.github.obhijatra.app.engine.api.QuestionNode
import io.github.obhijatra.app.engine.api.SavedRecord
import io.github.obhijatra.app.engine.api.SessionOptions
import org.junit.Assert.assertEquals
import org.junit.Test
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

/** A choice that was made and has left its list since stays, and every look of a question says so. */
@Config(sdk = [36])
internal class GoneChoicesTest : FormTest() {
    private val water = arrayOf(
        Triple("tube", "Tube well", "নলকূপ"),
        Triple("tap", "Piped water (tap)", "পাইপের পানি (ট্যাপ)"),
        Triple("pond", "Pond or river", "পুকুর বা নদী"),
        Triple("rain", "Rainwater", "বৃষ্টির পানি")
    )
    private val villages = Array(60) { Triple("v$it", "Village ${it + 1}", "গ্রাম ${it + 1}") }
    private val closed = setOf("tap", "v7")

    private fun TestForm.water(name: String, en: String, bn: String, tag: String, looks: String? = null) =
        chooseListed(name, en, bn, water, closed, tag, looks)

    private val form = TestForm("Water points")
        .water("main", "What is the main source of water?", "পানির প্রধান উৎস কী?", "select1")
        .water("others", "Which others are used?", "আর কোন উৎস ব্যবহার হয়?", "select")
        .water("box", "Where does the cattle drink?", "গরু কোথায় পানি খায়?", "select", "minimal")
        .water("score", "Which is the cleanest?", "সবচেয়ে পরিষ্কার কোনটি?", "select1", "likert")
        .water("order", "Put them in order", "এগুলো সাজান", "odk:rank")
        .chooseListed("village", "Which village is this?", "এটি কোন গ্রাম?", villages, closed)
        .chooseListed(
            "found",
            "Which is the next village?",
            "পাশের গ্রাম কোনটি?",
            villages,
            closed,
            appearance = "autocomplete"
        )
        .choose("asked", "Who was asked?", "কাকে জিজ্ঞাসা করা হয়েছে?", Triple("man", "A man", "একজন পুরুষ"))
    private val xml = """<data id="test" version="1"><main>tap</main><others>tap rain</others><box>tap pond</box>""" +
        "<score>tap</score><order>rain tap tube pond</order><village>v7</village><found>v7</found>" +
        "<asked>uncle</asked><meta><instanceID>uuid:1</instanceID></meta></data>"
    private val options = SessionOptions(draft = Draft(xml))

    private fun Walk.gone(name: String) = "$name (${word(R.string.fill_choice_gone)})"

    /** One thing to a screen reader: what it is called, that it has left the list, and whether it is chosen. */
    private fun Walk.row(name: String) = ui.onNode(hasText(name) and (isSelectable() or isToggleable()))

    private fun Walk.goneRow(name: String) = ui.onNode(
        hasText(name) and hasText(word(R.string.fill_choice_gone)) and (isSelectable() or isToggleable())
    )

    @Test
    fun `it is offered after the others, and says that it is no longer in the list`() = show(open(form, options)) {
        goTo("main")
        goneRow("Piped water (tap)").assertIsSelected()
        assertEquals(
            listOf("tube", "pond", "rain", "tap"),
            state.view.page!!.questions.single().choices.map { it.value }
        )
        row("Rainwater").performClick()
        settle()
        // Whoever pressed another one by mistake can still go back.
        goneRow("Piped water (tap)").assertIsNotSelected().performClick()
        settle()
        goneRow("Piped water (tap)").assertIsSelected()
        goTo("others")
        goneRow("Piped water (tap)").assertIsOn()
        goTo("score")
        goneRow("Piped water (tap)").assertIsSelected()
    }

    @Test
    fun `a box that opens the list says it too`() = show(open(form, options)) {
        goTo("box")
        val names = "Pond or river and ${gone("Piped water (tap)")}"
        ui.onNode(hasContentDescription(names, substring = true) and hasClickAction()).performClick()
        settle()
        goneRow("Piped water (tap)").assertIsOn()
    }

    @Test
    fun `among many it stands beside what is chosen`() = show(open(form, options)) {
        for (question in listOf("village", "found")) {
            goTo(question)
            sees(gone("Village 8"))
            search("v7", left = 1)
            goneRow("Village 8").assertIsSelected()
        }
    }

    @Test
    fun `one that the form does not know at all is shown with what the record holds`() = show(open(form, options)) {
        goTo("asked")
        goneRow("uncle").assertIsSelected()
    }

    @Test
    fun `it keeps its place in an order`() {
        val state = open(form, options)
        show(state) {
            goTo("order")
            ui.onNode(hasText("Piped water (tap)") and hasText(word(R.string.fill_choice_gone))).assertExists()
            sign(R.string.fill_rank_down, "label" to "Piped water (tap)")
        }
        assertEquals(
            Answer.Several(listOf("rain", "tube", "tap", "pond")),
            (wait { state.session.find("order") } as QuestionNode).answer
        )
    }

    @Test
    fun `everyone can see it`() {
        for (question in listOf("main", "box", "order", "village")) {
            for (look in listOf(Look.English, Look.Bangla, Look.EnglishSmallLarge, Look.BanglaSmallLarge, Look.Dark)) {
                shoot("gone-$question", look, form, options) { goTo(question) }
            }
        }
    }

    @Test
    fun `also in a finished record`() {
        for (look in listOf(Look.English, Look.Bangla, Look.BanglaSmallLarge)) {
            val language = if (look.language.startsWith("bn")) "bn" else "en"
            val reader = wait { RecordReader.open(form.load(), SavedRecord(xml), host, scope, language) }
            val said = reader.lines.filterIsInstance<ReadLine.Answered>().associate {
                it.question.field to RuntimeEnvironment.getApplication().said(it.question)
            }
            if (language == "en") {
                assertEquals("Piped water (tap) (no longer in the list)", said["main"])
                assertEquals("uncle (no longer in the list)", said["asked"])
            }
            showIn(look, "gone-record") {
                DsScreen({ DsTopBar(reader.definition.title, leave = Leave.BACK) }) { RecordView(reader) }
            }
            reader.close()
        }
    }
}
