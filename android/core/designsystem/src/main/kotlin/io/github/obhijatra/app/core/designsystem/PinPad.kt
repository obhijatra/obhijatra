// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem

import android.view.KeyEvent
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.textEntryKey
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words

/**
 * Large keys for the PIN, so that the phone's keyboard with its suggestions stays away. It is told only how many
 * digits there are, never which. Whoever has a keyboard types the digits there, wherever the focus is.
 *
 * @param length how many dots to show at least. A longer PIN gets more of them.
 * @param wrong the PIN just entered was not right; say what to do in words as well.
 * @param confirm the words for the key that ends a PIN of any length; without them there is no such key.
 * @param dots false where [DsPinDots] stand elsewhere on the screen.
 * @param keyHeight how high a key is at least.
 */
@Composable
fun DsPinPad(
    entered: Int,
    onDigit: (Int) -> Unit,
    onErase: () -> Unit,
    modifier: Modifier = Modifier,
    length: Int = 6,
    enabled: Boolean = true,
    wrong: Boolean = false,
    confirm: String? = null,
    onConfirm: () -> Unit = {},
    dots: Boolean = true,
    keyHeight: Dp = DsPinKeyHeight
) {
    val confirmKey = remember { FocusRequester() }
    val mayEnd = enabled && entered > 0
    var isTyped by remember { mutableStateOf(false) }
    OtherKeys { key, isHeld ->
        val digit = digitOf(key)
        when {
            digit != null -> if (enabled && !isHeld) onDigit(digit).also { isTyped = true }
            key == KeyEvent.KEYCODE_DEL -> if (mayEnd) onErase()
            key != KeyEvent.KEYCODE_ENTER && key != KeyEvent.KEYCODE_NUMPAD_ENTER -> return@OtherKeys false
            mayEnd && confirm != null && !isHeld -> onConfirm()
        }
        true
    }
    // Enter ends what was typed. Without this it would press whatever had the focus before.
    LaunchedEffect(entered) {
        if (isTyped && mayEnd && confirm != null) confirmKey.requestFocus()
        isTyped = false
    }
    Column(
        modifier.widthIn(max = 336.dp).alpha(if (enabled) 1f else FADED),
        verticalArrangement = Arrangement.spacedBy(DsTokens.space8),
        horizontalAlignment = Alignment.CenterHorizontally
    ) {
        if (dots) Dots(entered, maxOf(length, entered), wrong, Modifier.padding(bottom = DsTokens.space16))
        for (row in listOf(1..3, 4..6, 7..9)) {
            KeyRow(keyHeight) { for (digit in row) DigitKey(digit, enabled, onDigit) }
        }
        KeyRow(keyHeight) {
            val erase: @Composable () -> Unit = {
                SignKey(
                    DsIcons.Backspace,
                    words(R.string.collect_pin_erase),
                    mayEnd,
                    Color.Transparent,
                    Ds.colours.onSurface,
                    onErase
                )
            }
            if (confirm == null) Spacer(Modifier.weight(1f)) else erase()
            DigitKey(0, enabled, onDigit)
            if (confirm == null) {
                erase()
            } else {
                SignKey(
                    DsIcons.ArrowForward,
                    confirm,
                    mayEnd,
                    Ds.colours.primary,
                    Ds.colours.onPrimary,
                    onConfirm,
                    Modifier.focusRequester(confirmKey)
                )
            }
        }
    }
}

/** How high the keys are where there is room. */
val DsPinKeyHeight = 60.dp

/** What the dots and the keys look like while nothing can be entered. */
private const val FADED = 0.5f

/** The dots of [DsPinPad] alone, for a screen that has no room for them above the keys. */
@Composable
fun DsPinDots(
    entered: Int,
    modifier: Modifier = Modifier,
    length: Int = 6,
    enabled: Boolean = true,
    wrong: Boolean = false
) = Dots(entered, maxOf(length, entered), wrong, modifier.alpha(if (enabled) 1f else FADED))

private fun digitOf(key: Int): Int? = when (key) {
    in KeyEvent.KEYCODE_0..KeyEvent.KEYCODE_9 -> key - KeyEvent.KEYCODE_0
    in KeyEvent.KEYCODE_NUMPAD_0..KeyEvent.KEYCODE_NUMPAD_9 -> key - KeyEvent.KEYCODE_NUMPAD_0
    else -> null
}

@Composable
private fun Dots(entered: Int, count: Int, wrong: Boolean, modifier: Modifier) {
    val said = words(R.string.android_pin_digits, "n" to entered, "of" to count)
    val colour = if (wrong) Ds.colours.error else Ds.colours.primary
    FlowRow(
        modifier.clearAndSetSemantics {
            contentDescription = said
            liveRegion = LiveRegionMode.Polite
        },
        horizontalArrangement = Arrangement.spacedBy(DsTokens.space16, Alignment.CenterHorizontally),
        verticalArrangement = Arrangement.spacedBy(DsTokens.space12)
    ) {
        repeat(count) { i ->
            val dot = Modifier.size(16.dp)
            Box(
                if (i < entered) {
                    dot.background(colour, DsShapes.full)
                } else {
                    dot.border(2.dp, if (wrong) colour else Ds.colours.outline, DsShapes.full)
                }
            )
        }
    }
}

private class KeyRowScope(row: RowScope, val keyHeight: Dp) : RowScope by row

@Composable
private fun KeyRow(keyHeight: Dp, keys: @Composable KeyRowScope.() -> Unit) {
    Row(Modifier.fillMaxWidth(), Arrangement.spacedBy(DsTokens.spaceTargetGap)) {
        KeyRowScope(this, keyHeight).keys()
    }
}

@Composable
private fun KeyRowScope.DigitKey(digit: Int, enabled: Boolean, onDigit: (Int) -> Unit) {
    Key(enabled, Ds.colours.key, { onDigit(digit) }) {
        Text(formats().digits(digit.toString()), style = DsType.headlineS.copy(fontWeight = FontWeight.Normal))
    }
}

@Composable
private fun KeyRowScope.SignKey(
    sign: DsIcon,
    label: String,
    enabled: Boolean,
    ground: Color,
    ink: Color,
    onPress: () -> Unit,
    modifier: Modifier = Modifier
) {
    val looks = modifier.semantics { contentDescription = label }.alpha(if (enabled) 1f else 0.38f)
    Key(enabled, ground, onPress, looks) { DsIcon(sign, size = 28.dp, colour = ink) }
}

@Composable
private fun KeyRowScope.Key(
    enabled: Boolean,
    ground: Color,
    onPress: () -> Unit,
    modifier: Modifier = Modifier,
    content: @Composable () -> Unit
) {
    val haptics = LocalHapticFeedback.current
    Box(
        modifier
            .weight(1f)
            .heightIn(min = keyHeight)
            .focusRing(DsShapes.l)
            .clip(DsShapes.l)
            .ground(ground, DsShapes.l, Ds.colours.outline)
            .pressable(Role.Button, enabled) {
                haptics.performHapticFeedback(HapticFeedbackType.VirtualKey)
                onPress()
            }
            .semantics { textEntryKey() },
        contentAlignment = Alignment.Center
    ) { content() }
}
