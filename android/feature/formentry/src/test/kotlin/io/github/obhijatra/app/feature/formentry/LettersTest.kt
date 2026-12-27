// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.ui.test.SemanticsNodeInteractionCollection
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.hasText
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.QuestionNode
import io.github.obhijatra.app.engine.api.SessionOptions
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * The letter য় can be typed as one sign or as two that look the same. Whichever a keyboard or a code gives, the
 * record holds the one, as forms and their lists do, and what is searched for is found.
 */
internal class LettersTest : FormTest() {
    private val one = "\u09DF"
    private val two = "\u09AF\u09BC"

    /** Every other village is written the one way, the rest the other. */
    private val villages = Array(25) {
        Triple("${'a' + it}", "Village ${it + 1}", "আশ্র${if (it % 2 == 0) one else two} ${it + 1}")
    }

    private val form = TestForm()
        .ask("name", "Which hamlet is it?", "এটি কোন পাড়া?")
        .ask("same", "It is Moyna's", "এটি ম${one}নার", tag = "input", rules = "relevant=\"/data/name = 'ম${one}না'\"")
        .ask("notes", "What did you see?", "কী দেখলেন?", appearance = "multiline")
        .ask("code", "Which code is on the door?", "দরজায় কোন কোড আছে?", type = "barcode", tag = "input")
        .choose("village", "Which village is it?", "এটি কোন গ্রাম?", *villages)
        .choose("box", "And the next one?", "পাশেরটি?", *villages, appearance = "minimal autocomplete")
        // Enough questions for the contents to have a search.
        .apply { repeat(20) { ask("more$it", "More ${it + 1}", "আরও ${it + 1}") } }

    private fun SemanticsNodeInteractionCollection.seen() = fetchSemanticsNodes().size

    private fun FillState.answer(field: String) = (wait { session.find(field) } as QuestionNode).answer

    @Test
    fun `what is typed or scanned goes into the record in one way`() {
        val phone = Phone(scanner = { _, onCode -> DsButton("Read", { onCode(" ঘর-ম${two}না ") }) })
        val state = open(form)
        show(state, phone) {
            goTo("name")
            type("ম${two}না")
            next()
            assertEquals(Answer.Text("ম${one}না"), state.answer("name"))
            // The form compares it with the letter written the other way.
            assertEquals("same", state.view.page!!.questions.single().field)
            goTo("notes")
            type("ভ$one, ভ$two")
            goTo("code")
            assertEquals(Answer.Text("ভ$one, ভ$one"), state.answer("notes"))
            press(R.string.fill_scan)
            press("Read")
            assertEquals(Answer.Text("ঘর-ম${one}না"), state.answer("code"))
            type("ঘর-$two")
            // Whoever looks again finds what was typed, and nothing is wrong with it.
            goTo("name")
            assertEquals(Answer.Text("ঘর-$one"), state.answer("code"))
            sees("ম${one}না")
        }
        state.leave()
        until { host.hasLeft }
        assertFalse(host.drafts.last().xml.contains(two))
        assertTrue(host.drafts.last().xml.contains("<name>ম${one}না</name>"))
    }

    @Test
    fun `a long list and the contents find it either way`() {
        val start = SessionOptions(language = "bn", prefill = mapOf("name" to "ম${one}না"))
        val state = open(form, start)
        show(state) {
            for (letter in listOf(one, two)) {
                goTo("village")
                search("আশ্র$letter", left = villages.size)
                search("র$letter ৭", left = 2)
                sees("আশ্র$one 7")
                goTo("box")
                openList("পাশেরটি?")
                type("র$letter 8")
                later(1_000)
                await { ui.onAllNodes(hasText("আশ্র", substring = true) and !hasSetTextAction()).seen() == 2 }
                back()
                menu()
                press(R.string.fill_contents)
                await { ui.onAllNodes(hasSetTextAction()).seen() == 1 }
                type("ম${letter}নার")
                later(1_000)
                await { ui.onAllNodes(hasText("এটি ম${one}নার")).seen() == 1 }
                misses("এটি কোন গ্রাম?")
                back()
            }
        }
    }
}
