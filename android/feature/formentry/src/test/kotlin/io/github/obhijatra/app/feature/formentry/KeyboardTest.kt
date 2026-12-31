// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import android.view.KeyEvent
import androidx.compose.ui.graphics.toPixelMap
import androidx.compose.ui.test.captureToImage
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.isFocused
import androidx.compose.ui.test.isRoot
import androidx.compose.ui.test.onFirst
import androidx.compose.ui.test.onLast
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performImeAction
import io.github.obhijatra.app.core.designsystem.testing.Keyboard
import io.github.obhijatra.app.core.designsystem.tokens.DsSchemeLight
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.SessionOptions
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.robolectric.annotation.Config

/** Forms in the hands of somebody who works with a keyboard alone, on the smallest screen with the largest letters. */
@Config(sdk = [36], qualifiers = "en-rGB-w320dp-h470dp-xhdpi", fontScale = 2f)
internal class KeyboardTest : FormTest() {
    private fun scale(name: String) = TestForm().ask(
        name,
        "How satisfied?",
        "কত সন্তুষ্ট?",
        "int",
        "range",
        rules = "required=\"true()\"",
        attributes = "start=\"0\" end=\"10\" step=\"1\""
    )

    private fun Walk.answered() =
        (state.view.page!!.questions.first { it.answer is Answer.Number }.answer as Answer.Number).value

    @Test
    fun `a scale is reached, moved and left`() = show(open(scale("s").ask("t", "And why?", "কেন?"))) {
        val keys = Keyboard(ui, ::settle)
        keys.goTo("How satisfied?, " + word(R.string.fill_slider_empty))
        assertNull(state.view.page!!.questions.single().answer)
        // From the middle, where it stands until somebody moves it.
        keys.press(KeyEvent.KEYCODE_DPAD_RIGHT)
        assertEquals(6.0, answered(), 0.0)
        keys.press(KeyEvent.KEYCODE_DPAD_LEFT, KeyEvent.KEYCODE_DPAD_LEFT)
        assertEquals(4.0, answered(), 0.0)
        keys.press(KeyEvent.KEYCODE_MOVE_END, KeyEvent.KEYCODE_DPAD_RIGHT)
        assertEquals(10.0, answered(), 0.0)
        keys.hold(KeyEvent.KEYCODE_DPAD_LEFT, 6)
        assertEquals(3.0, answered(), 0.0)
        keys.press(KeyEvent.KEYCODE_MOVE_HOME)
        assertEquals(0.0, answered(), 0.0)
        // Whoever has only the arrows gets on from here too.
        keys.press(KeyEvent.KEYCODE_DPAD_DOWN)
        assertTrue(keys.focused.orEmpty(), "How satisfied?" !in keys.focused.orEmpty())
        keys.choose(word(R.string.common_next))
        sees("And why?")
    }

    @Test
    fun `the next key of the phone's own keyboard goes past a scale to the next box`() {
        val form = TestForm().group("all", "All", "সব", "field-list") {
            ask("a", "First", "প্রথম")
            ask("s", "Scale", "মাপ", "int", "range", attributes = "start=\"0\" end=\"10\" step=\"1\"")
            ask("b", "Second", "দ্বিতীয়")
        }
        show(open(form)) {
            ui.onAllNodes(hasSetTextAction()).onFirst().performClick()
            settle()
            ui.onNode(isFocused()).performImeAction()
            settle()
            val name = ui.onNode(isFocused()).fetchSemanticsNode().config.toString()
            assertTrue(name, "Second" in name)
        }
    }

    // ---- Every question ----

    @Test
    @Config(qualifiers = "bn-rBD-w320dp-h470dp-xhdpi")
    fun `everything on every page can be reached`() {
        show(open(Household.form(), SessionOptions(language = "bn")), TestPhone.with()) {
            val keys = Keyboard(ui, ::settle)
            for (name in PAGES) {
                goTo(name)
                assertEquals(name, emptyList<String>(), keys.missed())
            }
            state.goToEnd()
            settle()
            assertEquals("the end", emptyList<String>(), keys.missed())
        }
    }

    // ---- Where the focus is ----

    /** Whether the ring stands round what has the focus, in the window in front. */
    private fun Walk.isRinged(keys: Keyboard): Boolean {
        val at = checkNotNull(keys.focus()).boundsInRoot.inflate(4 * ui.density.density)
        val picture = ui.onAllNodes(isRoot()).onLast().captureToImage().toPixelMap()
        val columns = maxOf(at.left.toInt(), 0)..<minOf(at.right.toInt(), picture.width)
        val rows = maxOf(at.top.toInt(), 0)..<minOf(at.bottom.toInt(), picture.height)
        // Two sides of it are enough: what stands at an edge of the screen may lose the others.
        return rows.sumOf { y -> columns.count { x -> picture[x, y] == RING } } > at.width + at.height
    }

    @Test
    fun `what has the focus is seen to have it`() {
        val choices = Array(3) { Triple("f$it", "Fruit $it", "ফল $it") }
        val scale = "start=\"1\" end=\"5\" step=\"1\""
        val image = "mediatype=\"image/*\""
        val form = TestForm()
            .ask("stars", "How good?", "কেমন?", "int", "range", "rating", attributes = scale)
            .choose("order", "Which first?", "কোনটি আগে?", *choices, tag = "odk:rank")
            .choose("box", "Which one?", "কোনটি?", *choices, appearance = "minimal")
            .ask("look", "The well", "নলকূপ", media = mapOf("image" to "well.png"))
            .ask("drawn", "The pond", "পুকুর", "binary", "upload", "draw", attributes = image)
            .ask("photo", "A photo", "একটি ছবি", "binary", "upload", attributes = image)
        show(open(form), TestPhone.with()) {
            val keys = Keyboard(ui, ::settle)
            val places = mapOf(
                "stars" to listOf("3 of 5"),
                "order" to listOf(word(R.string.fill_rank_place, "label" to "Fruit 0"), "2"),
                "box" to listOf(word(R.string.fill_choose_one)),
                "look" to listOf(word(R.string.fill_picture_of, "name" to "The well")),
                "drawn" to listOf(word(R.string.fill_draw), word(R.string.fill_ink_red)),
                "photo" to listOf(word(R.string.fill_photo_take), "Click", word(R.string.fill_photo_given))
            )
            for ((name, way) in places) {
                goTo(name)
                for (words in way) {
                    keys.goTo(words)
                    // The two buttons of the design system have had theirs from the beginning.
                    assertTrue("$name: $words", isRinged(keys))
                    if (words != way.last()) keys.press(KeyEvent.KEYCODE_ENTER)
                }
                state.cover = null
                keys.press(KeyEvent.KEYCODE_ESCAPE)
            }
        }
        show(open(form)) {
            state.cover = Cover.Contents
            settle()
            val keys = Keyboard(ui, ::settle)
            await { ui.onAllNodes(hasText("How good?")).fetchSemanticsNodes().isNotEmpty() }
            keys.goTo("How good?")
            assertTrue("the contents", isRinged(keys))
        }
    }

    // ---- What goes away ----

    @Test
    fun `the focus stays at the question when what had it goes away`() {
        val fruits = Array(3) { Triple("f$it", "Fruit $it", "ফল $it") }
        val form = TestForm().choose("order", "Which first?", "কোনটি আগে?", *fruits, tag = "odk:rank")
            .ask("place", "Where is it?", "কোথায়?", "geopoint")
            .choose("list", "Which ones?", "কোনগুলো?", *fruits, tag = "select", appearance = "minimal")
        show(open(form), TestPhone.with()) {
            val keys = Keyboard(ui, ::settle)
            keys.choose(word(R.string.fill_rank_keep))
            assertEquals("Which first?", keys.focused)
            repeat(2) { keys.choose(word(R.string.fill_rank_down, "label" to "Fruit 0")) }
            // It is the last one now, and the arrow cannot be pressed any more.
            assertEquals("Which first?", keys.focused)
            goTo("place")
            keys.choose(word(R.string.fill_place_type))
            assertEquals("Where is it?", keys.focused)
            goTo("list")
            openList("Which ones?")
            press("Fruit 1")
            keys.choose(word(R.string.common_clear))
            assertEquals(word(R.string.common_done), keys.focused)
        }
    }

    private fun members() = TestForm().repeat("member", "Member", "সদস্য") { ask("name", "Name", "নাম") }

    private fun Walk.add(vararg names: String) = names.forEachIndexed { i, name ->
        press(if (i == 0) word(R.string.fill_entry_add, "label" to "Member") else word(R.string.common_add))
        type(name)
        next()
    }

    @Test
    fun `where an entry was deleted the keys go on with the next one`() = show(open(members())) {
        add("Rahima", "Karim")
        press(R.string.fill_add_no)
        goTo("member")
        val keys = Keyboard(ui, ::settle)

        fun delete(entry: String) {
            keys.choose(word(R.string.fill_entry_options, "title" to entry))
            keys.goTo(word(R.string.fill_entry_delete, "title" to entry), KeyEvent.KEYCODE_DPAD_DOWN)
            keys.press(KeyEvent.KEYCODE_ENTER)
            keys.choose(word(R.string.fill_entry_remove))
        }

        fun isAt(words: String) = assertTrue("$words, not ${keys.focused}", words in keys.focused.orEmpty())
        delete("Member 1")
        isAt("Karim")
        delete("Member 1")
        isAt(word(R.string.fill_entry_add, "label" to "Member"))
        keys.choose(word(R.string.common_undo))
        isAt("Karim")
    }

    @Test
    fun `on a page with other questions the keys go on at the entry that was added`() {
        val form = TestForm().group("all", "All", "সব", "field-list") {
            ask("village", "Village", "গ্রাম")
            repeat("member", "Member", "সদস্য") { ask("name", "Name", "নাম") }
        }
        show(open(form)) {
            val keys = Keyboard(ui, ::settle)
            keys.choose(word(R.string.fill_entry_add, "label" to "Member"))
            assertEquals("Member 1", keys.focused)
            keys.choose(word(R.string.fill_entry_options, "title" to "Member 1"))
            keys.goTo(word(R.string.fill_entry_delete, "title" to "Member 1"), KeyEvent.KEYCODE_DPAD_DOWN)
            keys.press(KeyEvent.KEYCODE_ENTER)
            assertEquals(word(R.string.fill_entry_add, "label" to "Member"), keys.focused)
        }
    }

    private companion object {
        val RING = DsSchemeLight.colorFocusRing

        /** The pages of [Household], each with a question of another kind. */
        val PAGES = (
            "welcome head house story people rice visit moved built start meeting water goods village month needs " +
                "health consent photo card place paper sign voice member animals"
            ).split(" ")
    }
}
