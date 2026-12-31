// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem

import android.graphics.Insets
import android.view.View
import android.view.WindowInsets
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.material3.SnackbarDuration
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.SnackbarResult
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.platform.testTag
import androidx.compose.ui.test.ComposeUiTest
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.assert
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsSelected
import androidx.compose.ui.test.getBoundsInRoot
import androidx.compose.ui.test.isHeading
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.v2.runComposeUiTest
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.height
import androidx.compose.ui.unit.width
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** Bars, whole screens, and what comes over them. One dp is two pixels here. */
@OptIn(ExperimentalTestApi::class)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36], qualifiers = "en-rGB-w360dp-h640dp-xhdpi")
class ScreensTest {
    private val pressed = mutableListOf<Any>()

    private fun show(content: @Composable () -> Unit, check: ComposeUiTest.() -> Unit) = runComposeUiTest {
        setContent { DsTheme(content = content) }
        check()
    }

    @Test
    fun theTopBarNamesTheScreenAndTheWayOut() = show({
        DsTopBar("Wells", subtitle = "House 27", leave = Leave.CLOSE, leaveLabel = "Save and close", onLeave = {
            pressed += "left"
        })
    }) {
        onNodeWithText("Wells").assert(isHeading())
        onNodeWithContentDescription("Save and close").performClick()
        assertEquals(listOf<Any>("left"), pressed)
    }

    @Test
    fun theBottomBarSaysWhatWaits() = show({
        val places = listOf(
            Place("Forms", DsIcons.Description),
            Place("Outbox", DsIcons.Outbox, 120, "120 records not sent yet")
        )
        DsBottomBar(places, 0, { pressed += it })
    }) {
        onNodeWithText("Forms").assertIsSelected()
        onNodeWithContentDescription("120 records not sent yet").performClick()
        onNodeWithText("99+", useUnmergedTree = true).assertExists()
        assertEquals(listOf<Any>(1), pressed)
    }

    @Test
    fun aMenuClosesWhenSomethingIsChosen() = show({ DsMenu(listOf(MenuItem("Refresh") { pressed += "new" })) }) {
        onNodeWithContentDescription("More options").performClick()
        onNodeWithText("Refresh").performClick()
        onNodeWithText("Refresh").assertDoesNotExist()
        assertEquals(listOf<Any>("new"), pressed)
    }

    /** A form over the three buttons of Android (48 dp) and a keyboard as high as given. */
    private fun showForm(keyboard: Int, check: ComposeUiTest.() -> Unit) {
        lateinit var view: View
        show({
            view = LocalView.current
            DsScreen(
                { DsTopBar("Wells") },
                actions = { DsActionArea { DsButton("Next", {}) } },
                bottomBar = { DsBottomBar(listOf(Place("Forms", DsIcons.Description)), 0, {}) }
            ) { Box(Modifier.matchParentSize().testTag("content")) }
        }) {
            runOnIdle {
                val insets = WindowInsets.Builder()
                    .setInsets(WindowInsets.Type.navigationBars(), Insets.of(0, 0, 0, 48 * 2))
                    .setInsets(WindowInsets.Type.ime(), Insets.of(0, 0, 0, keyboard * 2))
                    .build()
                view.rootView.dispatchApplyWindowInsets(insets)
            }
            waitForIdle()
            check()
        }
    }

    @Test
    fun withoutKeyboardBothBarsStandAtTheFoot() = showForm(keyboard = 0) {
        val button = onNodeWithText("Next").getBoundsInRoot()
        val place = onNodeWithText("Forms").getBoundsInRoot()
        assertTrue(button.bottom <= place.top)
        assertEquals((640 - 48).dp, place.bottom)
        assertTrue(onNodeWithTag("content").getBoundsInRoot().bottom <= button.top)
    }

    @Test
    fun theActionsStandOnTheKeyboard() = showForm(keyboard = 300) {
        assertEquals((640 - 300 - 8).dp, onNodeWithText("Next").getBoundsInRoot().bottom)
        onNodeWithText("Forms").assertDoesNotExist()
    }

    @Test
    fun aTallKeyboardLeavesTheRoomToTheAnswer() = showForm(keyboard = 400) {
        onNodeWithText("Next").assertDoesNotExist()
        assertEquals((640 - 400).dp, onNodeWithTag("content").getBoundsInRoot().bottom)
    }

    @Test
    fun theTopBarGetsAnEdgeWhenSomethingIsUnderIt() {
        var lifted: Boolean? = null
        show({
            val scroll = rememberScrollState(200)
            DsScreen({ lifted = LocalLifted.current }, scroll = scroll) {
                DsPage(scroll = scroll) { Box(Modifier.size(10.dp, 2000.dp)) }
            }
        }) {
            waitForIdle()
            assertEquals(true, lifted)
        }
    }

    @Test
    fun aDialogAsksAndASheetCloses() {
        show({ DsDialog("Delete?", "Delete draft", { pressed += "yes" }, { pressed += "no" }, dangerous = true) }) {
            onNodeWithText("Delete?").assert(isHeading())
            onNodeWithText("Cancel").performClick()
            onNodeWithText("Delete draft").performClick()
        }
        show({ DsSheet("Sending", { pressed += "closed" }) { Text("Three forms") } }) {
            onNodeWithText("Three forms").assertIsDisplayed()
            onNodeWithContentDescription("Close").performClick()
            waitForIdle()
        }
        assertEquals(listOf<Any>("no", "yes", "closed"), pressed)
    }

    @Test
    fun aSnackbarCanUndo() {
        val state = SnackbarHostState()
        var result: SnackbarResult? = null
        show({
            LaunchedEffect(Unit) {
                result = state.showSnackbar("Draft deleted", "Undo", duration = SnackbarDuration.Long)
            }
            DsSnackbars(state)
        }) {
            onNodeWithText("Undo").performClick()
            waitForIdle()
            assertEquals(SnackbarResult.ActionPerformed, result)
        }
    }

    @Test
    fun buttonsShareTheRoomOrStandInAColumn() = show({
        Column {
            for (width in listOf(300, 250, 150)) {
                SideBySide(Modifier.width(width.dp), gap = 10.dp) {
                    Box(Modifier.size(50.dp, 48.dp).testTag("a$width"))
                    Box(Modifier.size(130.dp, 60.dp).testTag("b$width"))
                }
            }
        }
    }) {
        fun bounds(tag: String) = onNodeWithTag(tag).getBoundsInRoot()
        assertEquals(145.dp, bounds("b300").width)
        assertEquals(155.dp, bounds("b300").left)
        assertEquals(60.dp, bounds("a300").height)
        // 60 dp are left over, so each gets 30 more.
        assertEquals(80.dp, bounds("a250").width)
        assertEquals(160.dp, bounds("b250").width)
        assertEquals(150.dp, bounds("a150").width)
        assertEquals(bounds("a150").bottom + 8.dp, bounds("b150").top)
    }
}
