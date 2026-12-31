// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.awaitHorizontalTouchSlopOrCancellation
import androidx.compose.foundation.gestures.horizontalDrag
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.input.pointer.positionChange
import androidx.compose.ui.unit.dp
import kotlin.math.abs

/** So far a finger has to go across, so that nobody turns a page by accident. */
private val FAR = 72.dp

/**
 * From question to question with a finger, for those who have turned that on. What is moved with a finger itself,
 * such as a slider, comes first, and so does scrolling.
 */
internal fun Modifier.swiped(form: FillState): Modifier = pointerInput(form) {
    awaitEachGesture {
        val finger = awaitFirstDown(requireUnconsumed = false)
        var across = 0f
        val moving = awaitHorizontalTouchSlopOrCancellation(finger.id) { change, over ->
            change.consume()
            across = over
        } ?: return@awaitEachGesture
        val isDone = horizontalDrag(moving.id) {
            across += it.positionChange().x
            it.consume()
        }
        if (isDone && abs(across) >= FAR.toPx()) form.swipe(isForward = across < 0)
    }
}

private fun FillState.swipe(isForward: Boolean) = when {
    view.stand != Stand.PAGE -> Unit
    isForward -> next()
    !view.screen.isFirst -> previous()
    else -> Unit
}
