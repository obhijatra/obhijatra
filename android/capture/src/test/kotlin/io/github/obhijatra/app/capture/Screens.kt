// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture

import androidx.annotation.StringRes
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.semantics.getOrNull
import androidx.compose.ui.test.SemanticsNodeInteraction
import androidx.compose.ui.test.hasClickAction
import androidx.compose.ui.test.junit4.ComposeContentTestRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.unit.dp
import androidx.test.core.app.ApplicationProvider
import com.github.takahirom.roborazzi.ExperimentalRoborazziApi
import com.github.takahirom.roborazzi.RoborazziOptions
import com.github.takahirom.roborazzi.RoborazziTaskType
import com.github.takahirom.roborazzi.captureRoboImage
import org.junit.Assert.assertTrue

/** A whole screen of the phone in plain Material 3. */
fun ComposeContentTestRule.show(content: @Composable () -> Unit) = setContent {
    MaterialTheme { Surface(Modifier.fillMaxSize()) { Box(Modifier.padding(16.dp)) { content() } } }
}

/** The wording in the language of the test. */
fun words(@StringRes id: Int): String =
    ApplicationProvider.getApplicationContext<android.content.Context>().getString(id)

fun ComposeContentTestRule.words(@StringRes id: Int): SemanticsNodeInteraction =
    onNodeWithText(io.github.obhijatra.app.capture.words(id))

/** Whatever can be pressed must be large enough for a thumb and must have a name for a screen reader. */
fun ComposeContentTestRule.assertEasyToPress() {
    val buttons = onAllNodes(hasClickAction()).fetchSemanticsNodes()
    assertTrue("nothing to press", buttons.isNotEmpty())
    buttons.forEach { node ->
        val names = node.config.getOrNull(SemanticsProperties.Text).orEmpty().map { it.text } +
            node.config.getOrNull(SemanticsProperties.ContentDescription).orEmpty()
        assertTrue("a button without a name", names.any(String::isNotBlank))
        val touch = node.touchBoundsInRoot
        val least = with(density) { 48.dp.toPx() } - 0.5f
        assertTrue("$names is ${touch.width} by ${touch.height} px", touch.width >= least && touch.height >= least)
    }
}

/** A picture to look at, in build/outputs/roborazzi. */
@OptIn(ExperimentalRoborazziApi::class)
fun ComposeContentTestRule.photograph(name: String) = onRoot().captureRoboImage(
    "build/outputs/roborazzi/$name.png",
    RoborazziOptions(taskType = RoborazziTaskType.Record)
)
