// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import androidx.compose.foundation.ScrollState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.relocation.BringIntoViewRequester
import androidx.compose.foundation.relocation.bringIntoViewRequester
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.core.designsystem.DsPinDots
import io.github.obhijatra.app.core.designsystem.DsPinKeyHeight
import io.github.obhijatra.app.core.designsystem.DsPinPad
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens

/** A PIN that is being entered: what its dots and its keys need to know. The digits themselves are not in it. */
internal class PinEntry(
    val entered: Int,
    val length: Int,
    val enabled: Boolean,
    val wrong: Boolean,
    val confirm: String,
    val onDigit: (Int) -> Unit,
    val onErase: () -> Unit,
    val onConfirm: () -> Unit
)

/**
 * Words above, keys below. The keys stand at the foot of the screen, in reach of the thumb, and stay where they are
 * when a message appears above them. Where the screen is too small for both, all of it moves; and on a phone that is
 * held sideways the words and the dots stand beside the keys, which fill the whole height.
 *
 * @param scroll from [keysInSight], so that nobody has to look for the keys first.
 * @param pin null for a page that only tells something in [content].
 * @param asks whose PIN it is, what to do, and what was wrong.
 * @param below what else can be done.
 */
@Composable
internal fun KeypadPage(
    scroll: ScrollState,
    pin: PinEntry?,
    asks: @Composable ColumnScope.() -> Unit = {},
    below: @Composable ColumnScope.() -> Unit = {},
    content: @Composable ColumnScope.() -> Unit = {}
) {
    BoxWithConstraints(Modifier.fillMaxSize(), Alignment.TopCenter) {
        if (pin != null && maxHeight < BOTH && maxWidth >= BOTH) {
            Beside(scroll, maxHeight, { Keys(pin, Modifier, dots = false, it) }) {
                content()
                asks()
                DsPinDots(
                    pin.entered,
                    Modifier.padding(vertical = DsTokens.space8),
                    pin.length,
                    pin.enabled,
                    pin.wrong
                )
                below()
            }
        } else {
            Stacked(scroll, maxHeight, content) {
                if (pin != null) {
                    asks()
                    Keys(pin, Modifier.padding(top = DsTokens.space4))
                    below()
                }
            }
        }
    }
}

/** As high as words and keys are one above the other, and wide enough for them side by side. */
private val BOTH = 480.dp

@Composable
private fun Keys(pin: PinEntry, modifier: Modifier, dots: Boolean = true, height: Dp = DsPinKeyHeight) = DsPinPad(
    pin.entered,
    pin.onDigit,
    pin.onErase,
    modifier,
    pin.length,
    pin.enabled,
    pin.wrong,
    pin.confirm,
    pin.onConfirm,
    dots,
    height
)

@Composable
private fun Stacked(
    scroll: ScrollState,
    whole: Dp,
    content: @Composable ColumnScope.() -> Unit,
    keys: @Composable ColumnScope.() -> Unit
) {
    Box(Modifier.fillMaxSize().verticalScroll(scroll), contentAlignment = Alignment.TopCenter) {
        Column(
            Modifier
                .widthIn(max = DsTokens.sizeSheetMax)
                .fillMaxWidth()
                .heightIn(min = whole)
                .padding(horizontal = DsTokens.spacePage, vertical = DsTokens.space8),
            Arrangement.SpaceBetween
        ) {
            Column(verticalArrangement = Arrangement.spacedBy(DsTokens.space12), content = content)
            Column(
                Modifier.fillMaxWidth().padding(top = DsTokens.space16),
                Arrangement.spacedBy(DsTokens.space8),
                Alignment.CenterHorizontally,
                keys
            )
        }
    }
}

/** Each side moves by itself where it is too high, so that no key takes the words away. */
@Composable
private fun Beside(
    scroll: ScrollState,
    whole: Dp,
    keys: @Composable (height: Dp) -> Unit,
    words: @Composable ColumnScope.() -> Unit
) {
    val room = whole - DsTokens.space8 * 2 - DsTokens.spaceTargetGap * 3
    Row(
        Modifier.widthIn(max = DsTokens.sizeSheetMax).padding(horizontal = DsTokens.spacePage),
        Arrangement.spacedBy(DsTokens.space24)
    ) {
        Column(
            Modifier.weight(1f).verticalScroll(scroll).heightIn(min = whole).padding(vertical = DsTokens.space8),
            Arrangement.spacedBy(DsTokens.space8, Alignment.CenterVertically),
            Alignment.CenterHorizontally,
            words
        )
        Box(
            Modifier
                .weight(1f)
                .verticalScroll(rememberScrollState(Int.MAX_VALUE))
                .heightIn(min = whole)
                .padding(vertical = DsTokens.space8),
            Alignment.Center
        ) { keys((room / 4).coerceIn(DsTokens.sizeTargetMin, DsPinKeyHeight)) }
    }
}

/** Shows the end of the page, where the keys are, unless there is something above them to [readFirst]. */
@Composable
internal fun keysInSight(readFirst: Boolean): ScrollState {
    val scroll = rememberScrollState(if (readFirst) 0 else Int.MAX_VALUE)
    LaunchedEffect(readFirst) { scroll.scrollTo(if (readFirst) 0 else scroll.maxValue) }
    return scroll
}

/** Moves the page, where that is needed, so that something new on it is seen, such as what was wrong. */
@Composable
internal fun Modifier.broughtInSight(): Modifier {
    val place = remember { BringIntoViewRequester() }
    LaunchedEffect(place) { place.bringIntoView() }
    return bringIntoViewRequester(place)
}
