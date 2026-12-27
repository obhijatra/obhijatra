// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem

import android.content.Context
import android.view.accessibility.AccessibilityManager
import androidx.compose.runtime.Composable
import androidx.compose.ui.focus.FocusManager
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.intl.LocaleList
import io.github.obhijatra.app.core.strings.Language
import io.github.obhijatra.app.core.strings.words
import kotlinx.coroutines.delay

/** Somebody hears the app: a finger on the screen reads out what is under it. */
fun isReadOut(context: Context): Boolean =
    context.getSystemService(AccessibilityManager::class.java)?.isTouchExplorationEnabled == true

/**
 * Before the focus is sent to a mistake: where it is there already, a screen reader would say nothing, as if the button
 * did not work. Others keep the focus, because with it the phone's keyboard would close and open again.
 */
suspend fun FocusManager.leaveToBeHeardAgain(context: Context) {
    if (!isReadOut(context)) return
    clearFocus()
    delay(HEARD_MS)
}

/** Compose tells Android ten times a second what has changed; what is undone in between is never heard of. */
private const val HEARD_MS = 100L
