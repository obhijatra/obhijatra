// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.test.ComposeUiTest
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.hasClickAction
import androidx.compose.ui.test.hasScrollToNodeAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollToNode
import androidx.compose.ui.test.v2.runComposeUiTest
import io.github.obhijatra.app.core.designsystem.Appearance
import io.github.obhijatra.app.core.designsystem.DsTheme
import io.github.obhijatra.app.core.strings.words
import java.util.TimeZone
import org.robolectric.RuntimeEnvironment

/** The wording [id] in English, as the screens of these tests show it. */
internal fun said(id: Int, vararg values: Pair<String, Any>): String =
    RuntimeEnvironment.getApplication().words(id, *values)

/** Shows [content] at [NOW] on an ordinary phone in English, for tests that press something. */
@OptIn(ExperimentalTestApi::class)
internal fun onScreen(content: @Composable () -> Unit, act: ComposeUiTest.() -> Unit) {
    TimeZone.setDefault(TimeZone.getTimeZone("Asia/Dhaka"))
    RuntimeEnvironment.setQualifiers("en-rGB-w360dp-h800dp-notnight-xhdpi")
    runComposeUiTest {
        setContent {
            DsTheme(Appearance()) { CompositionLocalProvider(LocalClock provides { NOW }, content = content) }
        }
        act()
    }
}

/** A long list draws only what is in sight. */
@OptIn(ExperimentalTestApi::class)
internal fun ComposeUiTest.scrollTo(what: SemanticsMatcher) {
    if (onAllNodes(what).fetchSemanticsNodes().isEmpty()) onNode(hasScrollToNodeAction()).performScrollToNode(what)
}

/** Presses what carries the words [text], after scrolling to it. */
@OptIn(ExperimentalTestApi::class)
internal fun ComposeUiTest.press(text: String) {
    val what = hasText(text) and hasClickAction()
    scrollTo(what)
    onNode(what).performClick()
    waitForIdle()
}
