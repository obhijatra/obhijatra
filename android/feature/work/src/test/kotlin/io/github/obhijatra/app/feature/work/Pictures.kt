// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.test.ComposeUiTest
import androidx.compose.ui.test.ExperimentalTestApi
import io.github.obhijatra.app.core.designsystem.testing.Look
import io.github.obhijatra.app.core.designsystem.testing.showIn
import java.util.TimeZone

/** English and Bangla, light and dark, a usual and a small phone, usual and large letters: each at least once. */
internal val FEW = listOf(
    Look.English,
    Look.Bangla,
    Look.DarkHighVisibility,
    Look.Dark,
    Look.EnglishSmallLarge,
    Look.BanglaSmallLarge
)

/**
 * Shows [content] at [NOW] in Dhaka in each of the [looks], takes a picture and checks that everyone can use it.
 * The pictures are in build/outputs/roborazzi/: look at them after a change.
 */
@OptIn(ExperimentalTestApi::class)
internal fun picture(
    name: String,
    looks: List<Look> = FEW,
    mayBreak: (String) -> Boolean = { false },
    before: ComposeUiTest.() -> Unit = {},
    content: @Composable () -> Unit
) {
    TimeZone.setDefault(TimeZone.getTimeZone("Asia/Dhaka"))
    for (look in looks) {
        showIn(look, name, mayBreak, before) {
            CompositionLocalProvider(LocalClock provides { NOW }, content = content)
        }
    }
}
