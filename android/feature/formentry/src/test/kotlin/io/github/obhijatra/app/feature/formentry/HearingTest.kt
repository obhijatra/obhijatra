// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import android.view.accessibility.AccessibilityNodeInfo.AccessibilityAction
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.isFocused
import androidx.compose.ui.test.onLast
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.test.performTextInput
import io.github.obhijatra.app.core.designsystem.testing.ScreenReader
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.SessionOptions
import java.time.LocalDate
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

/** What is said without being asked for, and how things are called, for somebody who does not see the form. */
@Config(sdk = [36], qualifiers = "en-rGB-w320dp-h470dp-xhdpi")
internal class HearingTest : FormTest() {
    private fun Walk.listens() = ScreenReader(ui.mainClock, ::settle)

    private fun fruits(count: Int) = Array(count) { Triple("f${it + 1}", "Fruit ${it + 1}", "ফল ${it + 1}") }

    private fun rank(count: Int) =
        TestForm().choose("order", "Which first?", "কোনটি আগে?", *fruits(count), tag = "odk:rank")

    // ---- Putting in order ----

    @Test
    fun `where a choice went is told, also in a list that is longer than the screen`() {
        for (count in listOf(3, 8)) {
            show(open(rank(count))) {
                val ear = listens()
                assertTrue("(no words)" !in ear.screen())
                for (place in 1..2) {
                    val told = ear.told { sign(R.string.fill_rank_down, "label" to "Fruit 1") }
                    val words = word(R.string.fill_rank_moved, "label" to "Fruit 1", "place" to place + 1, "n" to count)
                    assertEquals(listOf("live: $words"), told)
                }
            }
        }
    }

    @Test
    fun `an order that nobody has given does not sound like one`() = show(open(rank(3))) {
        fun places() = listens().screen().filter { "Place of Fruit" in it }.map { it.substringBefore(", Button") }
        assertTrue(places().isNotEmpty())
        assertTrue("${places()}", places().all { it.endsWith(word(R.string.fill_not_answered)) })
        press(R.string.fill_rank_keep)
        goTo("order")
        assertEquals("Place of Fruit 1: 1", places().first())
    }

    // ---- A scale ----

    private fun scale(end: Int) = TestForm().ask(
        "s",
        "How satisfied?",
        "কত সন্তুষ্ট?",
        "int",
        "range",
        attributes = "start=\"0\" end=\"$end\" step=\"1\""
    )

    private fun Walk.answered() = (state.view.page!!.questions.single().answer as Answer.Number).value

    private fun Walk.slides(forward: Boolean): Double {
        val way = if (forward) AccessibilityAction.ACTION_SCROLL_FORWARD else AccessibilityAction.ACTION_SCROLL_BACKWARD
        listens().act("How satisfied?", way.id)
        return answered()
    }

    @Test
    fun `a screen reader moves a scale by one step, also between only two`() {
        show(open(scale(1))) { assertEquals(listOf(1.0, 0.0, 1.0), listOf(true, false, true).map { slides(it) }) }
        show(open(scale(10))) {
            fun setTo(place: Float): Double {
                ui.onNode(hasContentDescription("How satisfied?"))
                    .performSemanticsAction(SemanticsActions.SetProgress) { move -> check(move(place)) }
                settle()
                return answered()
            }
            assertEquals(listOf(5.0, 8.0), listOf(5.4f, 7.6f).map(::setTo))
            assertEquals(listOf(9.0, 10.0, 9.0), listOf(true, true, false).map { slides(it) })
        }
    }

    // ---- What covers the form ----

    @Test
    fun `what covers the form is told, and a signature is not called a drawing`() {
        val form = TestForm().ask("look", "The well", "নলকূপ", media = mapOf("image" to "well.png")).ask(
            "sign",
            "Please sign",
            "সই করুন",
            "binary",
            "upload",
            "signature",
            attributes = "mediatype=\"image/*\""
        )
        show(open(form)) {
            goTo("look")
            val picture = word(R.string.fill_picture_of, "name" to "The well")
            assertEquals(
                listOf("screen: $picture"),
                listens().told { sign(R.string.fill_picture_of, "name" to "The well") }
            )
            sign(R.string.common_close)
            goTo("sign")
            assertEquals(listOf("screen: ${word(R.string.fill_sign)}"), listens().told { press(R.string.fill_sign) })
            val said = listens().screen()
            assertEquals("$said", 1, said.count { it == word(R.string.fill_sign_here) })
            assertTrue("$said", word(R.string.fill_draw_here) !in said)
        }
    }

    // ---- From page to page ----

    @Test
    fun `each question is told when it comes, also on a slow phone`() {
        val form = TestForm()
            .ask("name", "Your name", "আপনার নাম")
            .choose("water", "Which water?", "কোন পানি?", *fruits(2))
            .ask("place", "Where is it?", "কোথায়?", "geopoint")
        show(open(form)) {
            val ear = listens()
            type("Rahima")

            fun hears(question: String, move: () -> Unit) {
                val told = ear.told {
                    move()
                    // On a slow phone the next page and its focus are there before Android gets to hear of either.
                    ui.mainClock.advanceTimeBy(100)
                }
                assertEquals("focus: $question, heading", told.lastOrNull())
            }
            hears("Which water?", ::next)
            hears("Where is it?", ::next)
            hears("Which water?", ::previous)
        }
    }

    // ---- What comes by itself ----

    @Test
    fun `an answer that comes by a button is told`() {
        TestPhone.allowPlace()
        val form = TestForm()
            .ask("visit", "When was it?", "কবে?", "date")
            .ask("place", "Where is it?", "কোথায়?", "geopoint")
            .ask("paper", "The document", "দলিল", "binary", "upload", attributes = "mediatype=\"application/pdf\"")
        show(open(form), TestPhone.with()) {
            val ear = listens()
            assertTrue(ear.told { goTo("visit") }.none { "live: " in it })
            val today = RuntimeEnvironment.getApplication().formats.date(LocalDate.now())
            assertEquals(listOf("live: $today"), ear.told { press(R.string.common_today) })
            goTo("place")
            val told = ear.told { press(R.string.fill_place_use) }
            assertEquals("live: Location recorded, Accuracy ± 4 m", told.last())
            goTo("paper")
            val paper = state.view.page!!.questions.single()
            val given = ear.told {
                state.answers.giveFile(paper, "application/pdf", "land.pdf", { byteArrayOf(1, 2, 3).inputStream() })
                settle()
            }
            assertEquals("live: File (3 bytes)", given.last())
        }
    }

    private val image = "mediatype=\"image/*\""

    @Test
    fun `what the camera, a sheet to sign on or the scanner has brought is told, after the question`() {
        val form = TestForm()
            .ask("photo", "A photo", "একটি ছবি", "binary", "upload", attributes = image)
            .ask("sign", "Please sign", "সই করুন", "binary", "upload", "signature", attributes = image)
            .ask("card", "The card", "কার্ড", "barcode")
            .ask("secret", "Another card", "আরেকটি কার্ড", "barcode", appearance = "hidden-answer")
        show(open(form), TestPhone.with()) {
            val ear = listens()

            fun brings(question: String, words: String, act: () -> Unit) {
                val told = ear.told {
                    act()
                    await { state.cover == null && state.view.page!!.questions.single().isAnswered }
                }
                assertEquals("$told", listOf("focus: $question, heading"), told.filter { "focus: $question" in it })
                assertTrue("$told", told.last().startsWith("live: $words"))
                assertEquals("$told", 1, told.count { it.startsWith("live: $words") })
            }
            press(R.string.fill_photo_take)
            brings("A photo", "Photo (") { press("Click") }
            goTo("sign")
            press(R.string.fill_sign)
            type("Rahima")
            brings("Please sign", "Photo (") { press(R.string.common_done) }
            goTo("card")
            press(R.string.fill_scan)
            brings("The card", "HH-0101") { press("Read") }
            goTo("secret")
            press(R.string.fill_scan)
            brings("Another card", word(R.string.fill_scanned)) { press("Read") }
            // Nothing new has come, and nobody hears it again.
            press(R.string.fill_scan_again)
            val told = ear.told { press(R.string.fill_scan_type) }
            assertTrue("$told", told.none { it.startsWith("live: ") })
        }
    }

    @Test
    @Config(qualifiers = "en-rGB-w320dp-h1200dp-xhdpi")
    fun `a number that a button counts is told, and a code that was typed is not`() {
        val form = TestForm().group("all", "All", "সব", "field-list") {
            ask("hens", "How many hens?", "মুরগি কয়টি?", "int", appearance = "counter")
            ask("card", "The card", "কার্ড", "barcode")
            ask("day", "Which day?", "কোন দিন?", "date")
            ask("end", "What else?", "আর কী?")
        }
        show(open(form)) {
            val ear = listens()
            for (n in 1..2) assertEquals(listOf("live: $n"), ear.told { sign(R.string.fill_one_more) })

            fun goesOn(from: Int, text: String): List<String> {
                type(text, from)
                return ear.told {
                    ui.onAllNodes(hasSetTextAction())[from + 1].performClick()
                    settle()
                }.filter { it.startsWith("live: ") }
            }
            assertEquals(emptyList<String>(), goesOn(1, "HH-0102"))
            // How a day was understood is told.
            val day = RuntimeEnvironment.getApplication().formats.date(LocalDate.of(2026, 3, 5))
            assertEquals(listOf("live: $day"), goesOn(2, "5/3/2026"))
        }
    }

    @Test
    @Config(qualifiers = "en-rGB-w320dp-h800dp-xhdpi")
    fun `an order that is right as it stands is told when it is kept`() = show(open(rank(3))) {
        val told = listens().told { press(R.string.fill_rank_keep) }
        assertEquals(listOf("live: Fruit 1, Fruit 2 and Fruit 3"), told)
    }

    @Test
    @Config(qualifiers = "en-rGB-w320dp-h1200dp-xhdpi")
    fun `an answer that is taken away is told`() {
        val form = TestForm()
            .ask("name", "Your name", "আপনার নাম")
            .ask("visit", "When was it?", "কবে?", "date")
            .ask("photo", "A photo", "একটি ছবি", "binary", "upload", attributes = image)
        val none = "live: ${RuntimeEnvironment.getApplication().words(R.string.fill_not_answered)}"
        show(open(form), TestPhone.with()) {
            val ear = listens()
            type("Rahima")
            next()
            previous()
            menu()
            assertEquals(none, ear.told { press(R.string.fill_clear_answer) }.lastOrNull())
            next()
            press(R.string.common_today)
            type("yesterday")
            val told = ear.told { next() }
            assertTrue("a mistake is no missing answer: $told", none !in told && told.any { "focus: " in it })
            goTo("photo")
            press(R.string.fill_photo_take)
            press("Click")
            await { state.view.page!!.questions.single().isAnswered }
            assertEquals(none, ear.told { press(R.string.fill_photo_remove) }.lastOrNull())
            goTo("name")
            assertTrue(none !in ear.told { goTo("photo") })
        }
    }

    @Test
    @Config(qualifiers = "en-rGB-w320dp-h800dp-xhdpi")
    fun `in a list that opened, too, it is told that nothing is chosen any more`() {
        val form = TestForm().choose("goods", "Which?", "কোনটি?", *fruits(3), tag = "select", appearance = "minimal")
        show(open(form)) {
            openList("Which?")
            val ear = listens()
            repeat(2) {
                press("Fruit 2")
                assertEquals(
                    listOf("live: ${word(R.string.fill_not_answered)}"),
                    ear.told { press(R.string.common_clear) }
                )
            }
        }
    }

    @Test
    fun `an entry that was deleted is told by its name`() {
        val form = TestForm().repeat("member", "Member", "সদস্য") { ask("name", "Name", "নাম") }
        show(open(form)) {
            press(R.string.fill_entry_add, "label" to "Member")
            type("Karim")
            next()
            press(R.string.fill_add_no)
            goTo("member")
            sign(R.string.fill_entry_options, "title" to "Member 1")
            press(R.string.fill_entry_delete, "title" to "Member 1")
            val told = listens().told { press(R.string.fill_entry_remove) }
            assertEquals("$told", 1, told.count { word(R.string.fill_entry_removed, "title" to "Member 1") in it })
        }
    }

    @Test
    fun `an entry that is added to a page is told, and nothing moves for whoever sees it`() {
        val form = TestForm().group("all", "All", "সব", "field-list") {
            repeat("member", "Member", "সদস্য") { ask("name", "Name", "নাম") }
        }
        val button = hasText(RuntimeEnvironment.getApplication().words(R.string.fill_entry_add, "label" to "Member"))
        show(open(form)) {
            repeat(2) { press(R.string.fill_entry_add, "label" to "Member") }
            sees(R.string.fill_entry_add, "label" to "Member")
            // The question that is being answered, which is above the button.
            ui.onAllNodes(hasSetTextAction()).onLast().performClick()
            settle()

            fun place() = with(state.view.list) { firstVisibleItemIndex to firstVisibleItemScrollOffset }

            fun focused() = ui.onNode(isFocused()).fetchSemanticsNode().id

            val before = place() to focused()
            ui.onNode(button).performClick()
            settle()
            assertEquals(before, place() to focused())
        }
        show(open(form)) {
            val told = listens().told {
                ui.onNode(button).performClick()
                settle()
            }
            assertEquals("$told", "focus: Member 1, heading", told.lastOrNull())
        }
    }

    @Test
    fun `what Android has to allow first is told`() =
        show(open(TestForm().ask("place", "Where is it?", "কোথায়?", "geopoint"))) {
            val told = listens().told { press(R.string.fill_place_use) }
            assertEquals(listOf("screen: ${word(R.string.android_capture_place_ask)}"), told)
        }

    // ---- Every kind of question ----

    private fun hasWordsForAll(language: String) =
        show(open(Household.form(), SessionOptions(language = language)), TestPhone.with()) {
            val ear = listens()

            fun allHasWords(where: String) {
                val said = ear.screen()
                assertTrue("$where: $said", said.size > 2 && "(no words)" !in said)
            }

            fun opens(id: Int) {
                press(id)
                allHasWords(word(id))
                sign(R.string.common_close)
            }
            for (question in QUESTIONS) {
                goTo(question)
                allHasWords(question)
                when (question) {
                    "photo" -> opens(R.string.fill_photo_take)
                    "card" -> opens(R.string.fill_scan)
                    "sign" -> opens(R.string.fill_sign)
                }
            }
            menu()
            allHasWords("menu")
            press(R.string.fill_contents)
            allHasWords("contents")
            sign(R.string.common_close)
            state.goToEnd()
            settle()
            allHasWords("end")
        }

    @Test
    @Config(qualifiers = "en-rGB-w320dp-h2600dp-xhdpi")
    fun `nothing in a form is without words`() = hasWordsForAll("en")

    @Test
    @Config(qualifiers = "bn-rBD-w320dp-h2600dp-xhdpi")
    fun `nothing in a form is without words in Bangla`() = hasWordsForAll("bn")

    // ---- Being held up ----

    @Test
    fun `each time that a question holds somebody up is told`() {
        val required = "required=\"true()\""
        val form = TestForm()
            .ask("name", "Your name", "আপনার নাম", rules = required)
            .choose("water", "Which water?", "কোন পানি?", *fruits(2), rules = required)
            .group("both", "Both", "দুটোই", "field-list") {
                ask("one", "The first", "প্রথমটি", rules = required)
                ask("two", "The second", "দ্বিতীয়টি", rules = required)
            }
        for ((name, mistake) in mapOf(
            "name" to R.string.fill_answer_missing,
            "water" to R.string.fill_answer_missing,
            "both" to R.string.common_fix_problems
        )) {
            show(open(form)) {
                goTo(name)
                val ear = listens()
                repeat(3) {
                    val told = ear.told { next() }
                    assertTrue("$told", told.any { it.startsWith("focus: ") && word(mistake, "n" to 2) in it })
                    // Only what stands beside other questions is said by itself, too.
                    if (name != "both") assertTrue("$told", told.none { it.startsWith("live: ") })
                }
            }
        }
    }

    @Test
    fun `another mistake than before is told once`() {
        val rules = "required=\"true()\" constraint=\". &lt; 31\" jr:constraintMsg=\"No more than 30.\""
        show(open(TestForm().ask("n", "How many?", "কতজন?", "int", rules = rules))) {
            val ear = listens()
            for ((text, mistake) in listOf("" to word(R.string.fill_answer_missing), "33" to "No more than 30.")) {
                type(text)
                val told = ear.told { next() }
                assertEquals("$told", 1, told.count { mistake in it })
            }
        }
    }

    @Test
    @Config(qualifiers = "en-rGB-w320dp-h1200dp-xhdpi")
    fun `on a page of several the mistake is told when somebody goes on, and not again with all others`() {
        val required = "required=\"true()\""
        val form = TestForm().group("all", "All", "সব", "field-list") {
            ask("age", "How old?", "বয়স কত?", "int")
            choose("water", "Which water?", "কোন পানি?", *fruits(2), rules = required)
            choose("other", "What else?", "আর কী?", *fruits(2), rules = required)
            ask("name", "Your name", "আপনার নাম", rules = required)
        }
        show(open(form)) {
            val ear = listens()
            type("many")
            val letters = "live: ${word(R.string.common_error_prefix)} ${word(R.string.fill_number_letters)}"
            val told = ear.told {
                ui.onAllNodes(hasText("Fruit 1"))[0].performClick()
                settle()
            }
            assertEquals("$told", 1, told.count { it == letters })
            val refused = ear.told {
                state.answers.give(state.view.page!!.questions[1], Answer.One("nothing"))
                settle()
            }
            val words = "live: ${word(R.string.common_error_prefix)} ${word(R.string.fill_answer_refused)}"
            assertEquals(listOf(words), refused)
            val all = ear.told { next() }
            assertTrue("$all", "focus: ${word(R.string.common_fix_problems, "n" to 4)}, heading" in all)
            assertTrue("$all", all.none { it.startsWith("live: ") })
        }
    }

    // ---- Searching ----

    @Test
    fun `what a search finds is told, in a question and in the contents`() {
        val choices = Array(30) { Triple("v$it", "Village ${it + 1}", "গ্রাম ${it + 1}") }
        val form = TestForm().choose("village", "Which village?", "কোন গ্রাম?", *choices)
            .choose("box", "And which one next?", "তারপর কোনটি?", *choices, appearance = "minimal")
        repeat(MANY) { form.ask("q$it", "Question $it", "প্রশ্ন $it") }
        show(open(form)) {
            val ear = listens()

            fun finds() {
                val told = ear.told { search("30", left = 1) }
                assertTrue("$told", "live: ${word(R.string.common_results, "n" to 1)}" in told)
            }

            fun searches() {
                val told = ear.told {
                    ui.onNode(hasSetTextAction()).performTextInput("Vilage")
                    later(400)
                    await {
                        // On a busy computer the search ends later, and what it found is shown when time goes on.
                        ui.mainClock.advanceTimeBy(100)
                        ui.onAllNodes(hasText(word(R.string.common_no_match))).fetchSemanticsNodes().isNotEmpty()
                    }
                }
                assertTrue("$told", "live: ${word(R.string.common_no_match)}" in told)
            }
            goTo("village")
            finds()
            searches()
            goTo("box")
            openList("And which one next?")
            searches()
            press(R.string.common_done)
            menu()
            press(R.string.fill_contents)
            // They come from the engine, which works elsewhere.
            await { ui.onAllNodes(hasSetTextAction()).fetchSemanticsNodes().isNotEmpty() }
            searches()
        }
    }

    private companion object {
        /** One of each kind, and what repeats and what stands on a page together. */
        val QUESTIONS = (
            "head house story people rice visit moved start meeting water goods village month needs health consent " +
                "photo card place paper sign voice member animals"
            ).split(" ")
    }
}
