// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem.testing

import androidx.compose.runtime.Composable
import androidx.compose.ui.test.ComposeUiTest
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.v2.runComposeUiTest
import com.github.takahirom.roborazzi.ExperimentalRoborazziApi
import com.github.takahirom.roborazzi.RoborazziOptions
import com.github.takahirom.roborazzi.RoborazziTaskType
import com.github.takahirom.roborazzi.captureScreenRoboImage
import io.github.obhijatra.app.core.designsystem.Appearance
import io.github.obhijatra.app.core.designsystem.DsTheme
import org.robolectric.RuntimeEnvironment

/** One way in which a phone and its owner may show a screen. */
data class Look(
    val name: String,
    val language: String = "en-rGB",
    val width: Int = 360,
    val height: Int = 800,
    val fontScale: Float = 1f,
    val dark: Boolean = false,
    val highVisibility: Boolean = false
) {
    companion object {
        private const val BANGLA = "bn-rBD"
        val English = Look("en")
        val Bangla = Look("bn", BANGLA)
        val Dark = Look("en-dark", dark = true)
        val HighVisibility = Look("en-high", highVisibility = true)
        val DarkHighVisibility = Look("bn-dark-high", BANGLA, dark = true, highVisibility = true)
        val EnglishLarge = Look("en-large", fontScale = 2f)
        val BanglaLarge = Look("bn-large", BANGLA, fontScale = 2f)
        val EnglishSmall = Look("en-small", width = 320, height = 640)
        val BanglaSmall = Look("bn-small", BANGLA, width = 320, height = 640)

        /** The hardest: the smallest phone with the largest letters. */
        val EnglishSmallLarge = Look("en-small-large", width = 320, height = 640, fontScale = 2f)
        val BanglaSmallLarge = Look("bn-small-large", BANGLA, width = 320, height = 640, fontScale = 2f)

        /** For screens that arrange themselves in another way on a phone that is held sideways. */
        val Sideways = listOf(
            Look("en-sideways", width = 800, height = 360),
            Look("bn-sideways", BANGLA, width = 640, height = 320),
            Look("bn-sideways-large", BANGLA, width = 800, height = 360, fontScale = 2f)
        )

        /** Every kind once. */
        val All = listOf(
            English, Bangla, Dark, HighVisibility, DarkHighVisibility, EnglishLarge, BanglaLarge,
            EnglishSmall, BanglaSmall, EnglishSmallLarge, BanglaSmallLarge
        )
    }
}

/**
 * Shows [content] in the app's theme as [look] says, then takes a picture of the screen, dialogs and sheets included,
 * as `build/outputs/roborazzi/<name>-<look>.png`, and checks it with [assertFitForEveryone]. For tests that run with
 * Robolectric.
 *
 * @param before what to do on the screen before the picture is taken.
 */
@OptIn(ExperimentalTestApi::class, ExperimentalRoborazziApi::class)
fun showIn(
    look: Look,
    name: String,
    mayBreak: (String) -> Boolean = { false },
    before: ComposeUiTest.() -> Unit = {},
    content: @Composable () -> Unit
) {
    val night = if (look.dark) "night" else "notnight"
    RuntimeEnvironment.setQualifiers("${look.language}-w${look.width}dp-h${look.height}dp-$night-xhdpi")
    RuntimeEnvironment.setFontScale(look.fontScale)
    runComposeUiTest {
        setContent { DsTheme(Appearance(look.dark, look.highVisibility), content) }
        before()
        waitForIdle()
        captureScreenRoboImage(
            "build/outputs/roborazzi/$name-${look.name}.png",
            RoborazziOptions(taskType = RoborazziTaskType.Record)
        )
        assertFitForEveryone(mayBreak)
    }
}
