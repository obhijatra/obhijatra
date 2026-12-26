// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.ProgressBarRangeInfo
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.test.ComposeUiTest
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.assert
import androidx.compose.ui.test.assertHasClickAction
import androidx.compose.ui.test.assertHasNoClickAction
import androidx.compose.ui.test.assertIsEnabled
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.assertIsNotSelected
import androidx.compose.ui.test.assertIsOff
import androidx.compose.ui.test.assertIsOn
import androidx.compose.ui.test.assertIsSelected
import androidx.compose.ui.test.assertRangeInfoEquals
import androidx.compose.ui.test.hasStateDescription
import androidx.compose.ui.test.isHeading
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.v2.runComposeUiTest
import org.junit.Assert.assertEquals
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** What the parts do when they are pressed, and what they tell a screen reader. */
@OptIn(ExperimentalTestApi::class)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36], qualifiers = "en-rGB-w360dp-h800dp-xhdpi")
class PartsTest {
    private val pressed = mutableListOf<Any>()

    private fun show(content: @Composable () -> Unit, check: ComposeUiTest.() -> Unit) = runComposeUiTest {
        setContent { DsTheme(content = content) }
        check()
    }

    private fun hasRole(role: Role) = SemanticsMatcher.expectValue(SemanticsProperties.Role, role)

    @Test
    fun aButtonDoesItsWorkOnce() = show({
        Column {
            DsButton("Send", { pressed += "send" })
            DsButton("Sending", { pressed += "busy" }, busy = true)
            DsButton("Later", { pressed += "off" }, enabled = false)
        }
    }) {
        onNodeWithText("Send").assert(hasRole(Role.Button)).performClick()
        onNodeWithText("Sending").assertIsEnabled().assert(hasStateDescription("Working…")).performClick()
        onNodeWithText("Later").assertIsNotEnabled().performClick()
        assertEquals(listOf<Any>("send"), pressed)
    }

    @Test
    fun anIconButtonHasALabelAndMayStayOn() = show({
        Row {
            DsIconButton(DsIcons.Lock, "Lock", { pressed += "lock" })
            DsIconButton(DsIcons.Star, "Keep", { pressed += "keep" }, chosen = true)
        }
    }) {
        onNodeWithContentDescription("Lock").assert(hasRole(Role.Button)).performClick()
        onNodeWithContentDescription("Keep").assertIsOn().performClick()
        assertEquals(listOf<Any>("lock", "keep"), pressed)
    }

    @Test
    fun aRowIsOneThingToPress() = show({
        Column {
            DsHeading("Forms", action = "See all", onAction = { pressed += "all" })
            DsRow("Wells", supporting = "Version 3", onClick = { pressed += "wells" })
            DsRow("Phone", end = { DsStatus(RecordState.SENT) })
        }
    }) {
        onNodeWithText("Forms").assert(isHeading())
        onNodeWithText("See all").performClick()
        onNodeWithText("Version 3").assert(hasRole(Role.Button)).performClick()
        onNodeWithText("Phone").assertHasNoClickAction()
        assertEquals(listOf<Any>("all", "wells"), pressed)
    }

    @Test
    fun optionsAreChosenAnywhereOnTheirRow() = show({
        Column {
            Column(Modifier.selectableGroup()) {
                DsOption("Pond", true, { pressed += "pond" to it })
                DsOption("Rain", false, { pressed += "rain" to it }, supporting = "From the roof")
            }
            DsOption("Cows", true, { pressed += "cows" to it }, kind = OptionKind.ANY)
        }
    }) {
        onNodeWithText("Pond").assert(hasRole(Role.RadioButton)).assertIsSelected()
        onNodeWithText("From the roof").assertIsNotSelected().performClick()
        onNodeWithText("Cows").assert(hasRole(Role.Checkbox)).assertIsOn().performClick()
        assertEquals(listOf<Any>("rain" to true, "cows" to false), pressed)
    }

    @Test
    fun aSwitchIsPressedByItsWords() = show({ DsSwitch("Only over Wi-Fi", false, { pressed += it }) }) {
        onNodeWithText("Only over Wi-Fi").assert(hasRole(Role.Switch)).assertIsOff().performClick()
        assertEquals(listOf<Any>(true), pressed)
    }

    @Test
    fun aNoticeSpeaksUpAndCanBeAnswered() = show({
        DsNotice(
            "Little room is left.",
            tone = Tone.WARNING,
            heading = "Storage",
            action = "Free some room",
            onAction = { pressed += "free" },
            onDismiss = { pressed += "gone" }
        )
    }) {
        onNodeWithText("Storage").assert(isHeading())
        onNode(SemanticsMatcher.expectValue(SemanticsProperties.LiveRegion, LiveRegionMode.Polite)).assertExists()
        onNodeWithText("Free some room").performClick()
        onNodeWithContentDescription("Dismiss").performClick()
        assertEquals(listOf<Any>("free", "gone"), pressed)
    }

    @Test
    fun everyStateHasItsWords() = show({
        Column { for (state in RecordState.entries) DsStatus(state) }
    }) {
        for (words in listOf("Saved on this device", "Waiting to send", "Received by head office", "Needs attention")) {
            onNodeWithText(words).assertExists()
        }
    }

    @Test
    fun progressIsToldInNumbers() = show({
        Column {
            DsProgress("Forms", 0.25f)
            DsProgress("Photos", 0.4f, amount = "4 of 10")
        }
    }) {
        onNodeWithContentDescription("Forms").assertRangeInfoEquals(ProgressBarRangeInfo(0.25f, 0f..1f))
            .assert(hasStateDescription("25%"))
        onNodeWithContentDescription("Photos").assert(hasStateDescription("4 of 10"))
    }

    @Test
    fun aCardAndAnEmptyPlaceLeadOn() = show({
        Column {
            DsCard(onClick = { pressed += "card" }) { Text("House 27") }
            DsEmpty("No drafts", action = "Choose a form", onAction = { pressed += "form" })
            DsTiles(listOf(Tile("18", "Answered"), Tile("3", "Skipped")))
        }
    }) {
        onNodeWithText("House 27").assertHasClickAction().performClick()
        onNodeWithText("No drafts").assert(isHeading())
        onNodeWithText("Choose a form").performClick()
        // A number is read together with what it counts.
        onNodeWithText("18").assert(
            SemanticsMatcher("also says Answered") { node ->
                node.config[SemanticsProperties.Text].any { it.text == "Answered" }
            }
        )
        assertEquals(listOf<Any>("card", "form"), pressed)
    }
}
