// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem

import android.view.KeyEvent as AndroidKey
import android.view.View
import androidx.compose.foundation.gestures.ScrollableState
import androidx.compose.foundation.gestures.scrollBy
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.withFrameNanos
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusDirection
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.isAltPressed
import androidx.compose.ui.input.key.isCtrlPressed
import androidx.compose.ui.input.key.isShiftPressed
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onKeyEvent
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch

/**
 * Lets a keyboard move what [scroll] moves, also where nothing in it can have the focus: words that are only read could
 * not be reached otherwise. The arrows go from one thing to press to the next first, and move the page after the last.
 *
 * @param height how many pixels of the content are seen at once.
 */
@Composable
internal fun Modifier.movedByKeys(scroll: ScrollableState, height: () -> Int): Modifier {
    val focus = LocalFocusManager.current
    val line = with(LocalDensity.current) { LINE.toPx() }
    return onKeyEvent {
        val isDown = it.key == Key.PageDown || it.key == Key.DirectionDown
        val by = when (it.key) {
            // A line that was cut off at the edge is whole on the next page.
            Key.PageDown, Key.PageUp -> maxOf(height() / 2f, height() - line)

            Key.DirectionDown, Key.DirectionUp -> {
                val way = if (isDown) FocusDirection.Down else FocusDirection.Up
                if (it.type == KeyEventType.KeyDown && focus.moveFocus(way)) return@onKeyEvent true
                line
            }

            else -> return@onKeyEvent false
        }
        it.type == KeyEventType.KeyDown && scroll.dispatchRawDelta(if (isDown) by else -by) != 0f
    }
}

/** Where the focus is in a screen: in its content, in what stands below it, or in neither. */
internal class InScreen {
    val content = FocusRequester()
    var isInContent = false
    var isBelow = false
}

/**
 * Lets Tab stop in a [list] of which only words are in sight. What can be pressed further down is not there yet, so
 * Compose would pass over the whole list, and nobody would know that there is more.
 */
@Composable
internal fun Modifier.stoppedAt(list: LazyListState, place: InScreen): Modifier {
    val focus = LocalFocusManager.current
    val scope = rememberCoroutineScope()
    return onKeyEvent {
        val isPlainTab = it.key == Key.Tab && !it.isCtrlPressed && !it.isAltPressed
        if (!isPlainTab || it.type != KeyEventType.KeyDown || place.isInContent) return@onKeyEvent false
        val wasBelow = place.isBelow
        val isMoved = focus.moveFocus(if (it.isShiftPressed) FocusDirection.Previous else FocusDirection.Next)
        val isPassedOver = if (it.isShiftPressed) wasBelow && !place.isBelow else !wasBelow && place.isBelow
        if (isPassedOver && !place.isInContent) scope.launch { list.goOnTo(place.content) }
        isMoved
    }
}

/** Moves the list until something in it can have the focus. */
private suspend fun LazyListState.goOnTo(content: FocusRequester) {
    val item = firstVisibleItemIndex
    val offset = firstVisibleItemScrollOffset
    while (canScrollForward) {
        scrollBy(layoutInfo.viewportSize.height / 2f)
        withFrameNanos { }
        if (content.requestFocus()) return
    }
    // There are only words. They stay where they were being read.
    scrollToItem(item, offset)
}

/**
 * Lets Tab lead out of a box for several lines, to the next thing or back to the one before, as Android's own boxes do.
 * Compose would write a tab into the text, and whoever has only a keyboard would never get out again.
 */
@Composable
internal fun Modifier.leftByTab(): Modifier {
    val focus = LocalFocusManager.current
    return onPreviewKeyEvent {
        if (it.key != Key.Tab || it.isCtrlPressed || it.isAltPressed) return@onPreviewKeyEvent false
        if (it.type == KeyEventType.KeyDown) {
            focus.moveFocus(if (it.isShiftPressed) FocusDirection.Previous else FocusDirection.Next)
        }
        true
    }
}

/** A line of text with the largest letters, and a little more. */
private val LINE = 64.dp

/**
 * Hears the keys that nothing on the screen has wanted, whatever has the focus, and also while the phone is being
 * touched and nothing has it. [onKey] gets the code of each key when it goes down, and whether it is being held. It
 * says whether it has used it.
 */
@Composable
internal fun OtherKeys(onKey: (key: Int, isHeld: Boolean) -> Boolean) {
    val view = LocalView.current
    val current by rememberUpdatedState(onKey)
    DisposableEffect(view) {
        val listener = View.OnUnhandledKeyEventListener { _, event ->
            event.action == AndroidKey.ACTION_DOWN && current(event.keyCode, event.repeatCount > 0)
        }
        view.addOnUnhandledKeyEventListener(listener)
        onDispose { view.removeOnUnhandledKeyEventListener(listener) }
    }
}
