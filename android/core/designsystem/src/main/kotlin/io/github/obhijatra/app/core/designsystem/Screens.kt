// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem

import androidx.compose.foundation.ScrollState
import androidx.compose.foundation.background
import androidx.compose.foundation.focusGroup
import androidx.compose.foundation.gestures.ScrollableState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.consumeWindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.ime
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHostState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.State
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalWindowInfo
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens

/**
 * A whole screen: a bar at the top, content that moves, and what stays in reach of the thumb.
 *
 * @param scroll what moves in [content]; as soon as something is hidden under the top bar, the bar shows an edge.
 * @param actions a [DsActionArea], which rises above the keyboard and leaves where the keyboard needs the room.
 * @param bottomBar a [DsBottomBar], which the keyboard covers.
 * @param content is placed between the bars, clear of the keyboard and of the phone's own bars.
 */
@Composable
fun DsScreen(
    topBar: @Composable () -> Unit,
    modifier: Modifier = Modifier,
    scroll: ScrollableState? = null,
    actions: (@Composable () -> Unit)? = null,
    bottomBar: (@Composable () -> Unit)? = null,
    snackbars: SnackbarHostState? = null,
    content: @Composable BoxScope.() -> Unit
) {
    val keyboard by keyboardRoom()
    var height by remember { mutableIntStateOf(0) }
    val place = remember { InScreen() }
    val moved = if (scroll == null) modifier else modifier.movedByKeys(scroll) { height }
    Scaffold(
        if (scroll is LazyListState) moved.stoppedAt(scroll, place) else moved,
        topBar = {
            CompositionLocalProvider(LocalLifted provides (scroll?.canScrollBackward == true), content = topBar)
        },
        bottomBar = {
            val places = bottomBar.takeIf { keyboard == Keyboard.AWAY }
            Column(Modifier.imePadding().onFocusChanged { place.isBelow = it.hasFocus }) {
                if (actions != null && keyboard != Keyboard.NEEDS_ROOM) {
                    val below = if (places ==
                        null
                    ) {
                        Modifier
                    } else {
                        Modifier.consumeWindowInsets(WindowInsets.navigationBars)
                    }
                    Box(below) { actions() }
                }
                places?.invoke()
            }
        },
        snackbarHost = { if (snackbars != null) DsSnackbars(snackbars) },
        containerColor = Ds.colours.surface,
        contentColor = Ds.colours.onSurface,
        contentWindowInsets = WindowInsets.safeDrawing
    ) { bars ->
        Box(
            Modifier
                .fillMaxSize()
                .padding(bars)
                .consumeWindowInsets(bars)
                .onSizeChanged { height = it.height }
                .onFocusChanged { place.isInContent = it.hasFocus }
                .focusRequester(place.content)
                .focusGroup(),
            content = content
        )
    }
}

private enum class Keyboard { AWAY, OPEN, NEEDS_ROOM }

/** On a small phone with a tall keyboard, what is written matters more than the buttons under it. */
@Composable
private fun keyboardRoom(): State<Keyboard> {
    val ime = WindowInsets.ime
    val density = LocalDensity.current
    val height = LocalWindowInfo.current.containerSize.height
    return remember(ime, density, height) {
        derivedStateOf {
            val taken = ime.getBottom(density)
            when {
                taken == 0 -> Keyboard.AWAY
                height - taken < with(density) { 300.dp.roundToPx() } -> Keyboard.NEEDS_ROOM
                else -> Keyboard.OPEN
            }
        }
    }
}

/** The usual content of a screen: one column that scrolls, with margins, and not wider than is good to read. */
@Composable
fun DsPage(
    modifier: Modifier = Modifier,
    scroll: ScrollState = rememberScrollState(),
    gap: Dp = DsTokens.space16,
    content: @Composable ColumnScope.() -> Unit
) {
    Box(modifier.fillMaxSize().verticalScroll(scroll), contentAlignment = Alignment.TopCenter) {
        Column(
            Modifier
                .widthIn(max = DsTokens.sizeSheetMax)
                .fillMaxWidth()
                .padding(horizontal = DsTokens.spacePage, vertical = DsTokens.space16),
            verticalArrangement = Arrangement.spacedBy(gap),
            content = content
        )
    }
}

/**
 * One or two buttons that stay in reach while the rest of the screen moves. The one that leads on comes last. Give
 * them no width: they share it, or stand one above the other where letters are large.
 */
@Composable
fun DsActionArea(modifier: Modifier = Modifier, content: @Composable () -> Unit) {
    Column(modifier.fillMaxWidth().background(Ds.colours.bar)) {
        DsDivider()
        SideBySide(
            Modifier
                .windowInsetsPadding(WindowInsets.navigationBars)
                .fillMaxWidth()
                .padding(horizontal = DsTokens.spacePage, vertical = DsTokens.space8),
            content = content
        )
    }
}
