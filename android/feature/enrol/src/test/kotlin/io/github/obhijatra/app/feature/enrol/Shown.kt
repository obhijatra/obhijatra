// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import android.content.pm.PackageManager.PERMISSION_GRANTED
import androidx.activity.ComponentActivity
import androidx.compose.runtime.Composable
import androidx.compose.ui.test.AndroidComposeUiTest
import androidx.compose.ui.test.ComposeUiTest
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.assert
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.hasAnyAncestor
import androidx.compose.ui.test.hasClickAction
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.hasStateDescription
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.isDialog
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.v2.runAndroidComposeUiTest
import io.github.obhijatra.app.core.designsystem.DsTheme
import org.robolectric.Shadows.shadowOf

/** For tests of what a screen does; [LooksTest] is about what it looks like. */
@OptIn(ExperimentalTestApi::class)
internal fun shown(content: @Composable () -> Unit, check: AndroidComposeUiTest<ComponentActivity>.() -> Unit) =
    runAndroidComposeUiTest<ComponentActivity> {
        setContent { DsTheme(content = content) }
        check()
    }

/** Presses what has these [words], written or only for a screen reader. */
@OptIn(ExperimentalTestApi::class)
internal fun ComposeUiTest.press(words: String) {
    onNode((hasText(words) or hasContentDescription(words)) and hasClickAction()).performClick()
    waitForIdle()
}

/** The same for words that stand on the page behind the dialog as well. */
@OptIn(ExperimentalTestApi::class)
internal fun ComposeUiTest.pressInDialog(words: String) {
    onNode(hasText(words) and hasClickAction() and hasAnyAncestor(isDialog())).performClick()
    waitForIdle()
}

/** Android's own way back: a swipe or the button at the foot of the phone. */
@OptIn(ExperimentalTestApi::class)
internal fun AndroidComposeUiTest<ComponentActivity>.goBack() {
    runOnIdle { activity!!.onBackPressedDispatcher.onBackPressed() }
    waitForIdle()
}

/** The person says yes to what Android has just asked. */
@Suppress("DEPRECATION")
@OptIn(ExperimentalTestApi::class)
internal fun AndroidComposeUiTest<ComponentActivity>.allow() {
    runOnIdle {
        val asked = shadowOf(activity!!).lastRequestedPermission
        val names = asked.requestedPermissions
        shadowOf(activity!!.application).grantPermissions(*names)
        activity!!.onRequestPermissionsResult(asked.requestCode, names, IntArray(names.size) { PERMISSION_GRANTED })
    }
    waitForIdle()
}

@OptIn(ExperimentalTestApi::class)
internal fun ComposeUiTest.assertGone(vararg words: String) {
    for (word in words) onNodeWithText(word).assertDoesNotExist()
}

/** The box to write in under this [label]. */
@OptIn(ExperimentalTestApi::class)
internal fun ComposeUiTest.field(label: String) = onNode(hasText(label) and hasSetTextAction())

/** An error is one sentence for a screen reader, with a word in front that says what it is. */
@OptIn(ExperimentalTestApi::class)
internal fun ComposeUiTest.assertSaid(words: String) {
    onNodeWithContentDescription(words, substring = true).assertIsDisplayed()
}

@OptIn(ExperimentalTestApi::class)
internal fun ComposeUiTest.assertProgress(of: String, amount: String) {
    onNodeWithContentDescription(of).assertIsDisplayed().assert(hasStateDescription(amount))
}
