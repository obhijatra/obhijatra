// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem

import android.view.KeyEvent
import androidx.compose.foundation.ScrollState
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.text.input.TextFieldLineLimits
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.test.ComposeUiTest
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.getBoundsInRoot
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.v2.runComposeUiTest
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.height
import io.github.obhijatra.app.core.designsystem.testing.Keyboard
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** The parts in the hands of somebody who has a keyboard, or a switch that sends its keys, and does not touch. */
@OptIn(ExperimentalTestApi::class)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36], qualifiers = "en-rGB-w320dp-h470dp-xhdpi")
class KeyboardTest {
    private fun show(content: @Composable () -> Unit, check: ComposeUiTest.(Keyboard) -> Unit) = runComposeUiTest {
        setContent { DsTheme(content = content) }
        waitForIdle()
        check(Keyboard(this, ::waitForIdle))
    }

    // ---- The PIN ----

    private var pin by mutableStateOf("")
    private val confirmed = mutableListOf<String>()

    @Composable
    private fun Pad(enabled: Boolean = true) = Column {
        DsButton("Another person", { confirmed += "another person" })
        DsPinPad(
            pin.length,
            { pin += it },
            { pin = pin.dropLast(1) },
            enabled = enabled,
            confirm = "Unlock",
            onConfirm = { confirmed += pin }
        )
    }

    @Test
    fun aPINIsTypedAndConfirmedBySomebodyWhoHasTouchedTheScreenBefore() = show({ Pad() }) { keys ->
        keys.type("4829")
        assertEquals("4829", pin)
        keys.press(KeyEvent.KEYCODE_DEL)
        assertEquals("482", pin)
        keys.press(KeyEvent.KEYCODE_NUMPAD_9, KeyEvent.KEYCODE_NUMPAD_1, KeyEvent.KEYCODE_NUMPAD_5)
        keys.press(KeyEvent.KEYCODE_ENTER)
        assertEquals(listOf("482915"), confirmed)
    }

    @Test
    fun digitsAreTypedWhereverTheFocusIsAndEnterEndsThem() = show({ Pad() }) { keys ->
        keys.goTo("Another person")
        keys.type("482915")
        assertEquals("482915", pin)
        assertEquals("Unlock", keys.focused)
        keys.press(KeyEvent.KEYCODE_ENTER)
        assertEquals(listOf("482915"), confirmed)
    }

    @Test
    fun theKeysOnTheScreenCanBePressedByEnter() = show({ Pad() }) { keys ->
        keys.choose("7")
        assertEquals("7", pin)
        assertEquals("7", keys.focused)
    }

    @Test
    fun nothingIsTypedWhileThePINIsBeingLookedAt() = show({ Pad(enabled = false) }) { keys ->
        pin = "482915"
        keys.type("7")
        keys.press(KeyEvent.KEYCODE_DEL)
        assertEquals("482915", pin)
        keys.press(KeyEvent.KEYCODE_ENTER)
        assertTrue(confirmed.none { it == "482915" })
    }

    // ---- Boxes ----

    @Test
    fun aSearchThatIsClearedKeepsTheFocus() {
        val text = TextFieldState()
        show({
            Column {
                DsButton("Close the form", {})
                DsSearchField(text, "Search people")
            }
        }) { keys ->
            keys.goTo("Search people")
            keys.type("Rahima")
            keys.choose("Clear")
            assertEquals("", text.text.toString())
            assertEquals("Search people", keys.focused)
            keys.type("K")
            assertEquals("K", text.text.toString())
        }
    }

    @Test
    fun tabLeadsOutOfABoxForSeveralLinesAndBackIntoIt() {
        val text = TextFieldState("One")
        show({
            Column {
                DsButton("Before", {})
                DsTextField(text, "Story", lines = TextFieldLineLimits.MultiLine(minHeightInLines = 3))
                DsButton("After", {})
            }
        }) { keys ->
            keys.goTo("Story")
            keys.press(KeyEvent.KEYCODE_ENTER)
            keys.press(KeyEvent.KEYCODE_TAB)
            assertEquals("After", keys.focused)
            repeat(2) { keys.press(KeyEvent.KEYCODE_TAB, held = KeyEvent.META_SHIFT_ON) }
            assertEquals("Before", keys.focused)
            assertEquals("One\n", text.text.toString())
        }
    }

    // ---- Pages to read ----

    private val scroll = ScrollState(0)

    @Composable
    private fun Lines() = repeat(LINES) { Text("Line ${it + 1}", Modifier.testTag("line $it")) }

    @Test
    fun aPageOfTextMovesByTheArrowsAndByWholePagesWithoutALineLeftOut() = show({
        DsScreen(
            { DsTopBar("Licences", leave = Leave.BACK) },
            scroll = scroll,
            actions = { DsActionArea { DsButton("They are the same", {}) } }
        ) { DsPage(scroll = scroll) { Lines() } }
    }) { keys ->
        // Down leads from the bar to the buttons first, and from there there is only the text left to move.
        keys.press(KeyEvent.KEYCODE_TAB, KeyEvent.KEYCODE_DPAD_DOWN, KeyEvent.KEYCODE_DPAD_DOWN)
        assertTrue("the arrows do not move the page", scroll.value > 0)
        while (scroll.value > 0) keys.press(KeyEvent.KEYCODE_PAGE_UP)

        val seen = mutableSetOf<Int>()
        val top = onNodeWithText("Licences").getBoundsInRoot().bottom
        val foot = onNodeWithText("They are the same").getBoundsInRoot().top
        repeat(LINES) {
            for (line in 0 until LINES) {
                val at = onNodeWithTag("line $line").getBoundsInRoot()
                if (at.height > 0.dp && at.top >= top && at.bottom <= foot) seen += line
            }
            keys.press(KeyEvent.KEYCODE_PAGE_DOWN)
        }
        assertEquals(scroll.maxValue, scroll.value)
        assertEquals((0 until LINES).toList(), seen.sorted())
    }

    private val list = LazyListState()

    /** A list between two buttons that begins with more words than fit on the screen. */
    @Composable
    private fun Rows(pressable: String?) = DsScreen(
        { DsButton("Above", {}) },
        scroll = list,
        bottomBar = { DsButton("Below", {}) }
    ) {
        LazyColumn(state = list) {
            items(LINES) { Text("Line ${it + 1}") }
            if (pressable != null) item { DsButton(pressable, {}) }
        }
    }

    @Test
    fun tabStopsAtWhatStandsFurtherDownInAList() = show({ Rows("Open") }) { keys ->
        keys.goTo("Above")
        keys.press(KeyEvent.KEYCODE_TAB)
        assertEquals("Open", keys.focused)
        keys.press(KeyEvent.KEYCODE_TAB)
        assertEquals("Below", keys.focused)
        runOnIdle { runBlocking { list.scrollToItem(0) } }
        keys.press(KeyEvent.KEYCODE_TAB, held = KeyEvent.META_SHIFT_ON)
        assertEquals("Open", keys.focused)
        keys.press(KeyEvent.KEYCODE_TAB, held = KeyEvent.META_SHIFT_ON)
        assertEquals("Above", keys.focused)
    }

    @Test
    fun tabPassesOverAListOfWordsAndLeavesItWhereItWas() = show({ Rows(null) }) { keys ->
        keys.goTo("Above")
        keys.press(KeyEvent.KEYCODE_TAB)
        assertEquals("Below", keys.focused)
        assertEquals(0, list.firstVisibleItemIndex)
        keys.press(KeyEvent.KEYCODE_TAB)
        assertEquals("Above", keys.focused)
    }

    @Test
    fun theWordsOfASheetCanBeReadToTheEndAndEscapeClosesIt() = show({
        DsSheet("Forgotten", { confirmed += "closed" }, actions = { DsButton("Enter a code", {}) }) { Lines() }
    }) { keys ->
        repeat(LINES) { keys.press(KeyEvent.KEYCODE_PAGE_DOWN) }
        onNodeWithTag("line ${LINES - 1}").assertIsDisplayed()
        keys.press(KeyEvent.KEYCODE_ESCAPE)
        assertEquals(listOf("closed"), confirmed)
    }

    @Test
    fun theArrowsMoveInASheetAndNotBehindIt() = show({
        Column { for (n in 1..3) DsButton("Behind $n", {}) }
        DsSheet("Which one?", {}) { for (n in 1..3) DsButton("In front $n", {}) }
    }) { keys ->
        keys.goTo("Close")
        for (n in 1..3) {
            keys.press(KeyEvent.KEYCODE_DPAD_DOWN)
            assertEquals("In front $n", keys.focused)
        }
        keys.press(KeyEvent.KEYCODE_DPAD_UP)
        assertEquals("In front 2", keys.focused)
    }

    @Test
    fun theWordsOfAQuestionCanBeReadToTheEnd() = show({
        DsDialog("Delete?", "Delete draft", {}, {}) { Lines() }
    }) { keys ->
        repeat(LINES) { keys.press(KeyEvent.KEYCODE_PAGE_DOWN) }
        onNodeWithTag("line ${LINES - 1}").assertIsDisplayed()
    }

    private companion object {
        const val LINES = 40
    }
}
