// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.input.InputTransformation
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.foundation.text.input.clearText
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.text.input.ImeAction
import io.github.obhijatra.app.core.designsystem.ButtonKind
import io.github.obhijatra.app.core.designsystem.DsActionArea
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsPage
import io.github.obhijatra.app.core.designsystem.DsScreen
import io.github.obhijatra.app.core.designsystem.DsSecretField
import io.github.obhijatra.app.core.designsystem.DsTopBar
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.Leave
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.designsystem.leaveToBeHeard
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.Formats
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.errorWords
import io.github.obhijatra.app.core.strings.words

/** What is wrong with the PINs that were typed. */
sealed interface PinFault {
    data object OldMissing : PinFault

    /** The old PIN is not right. After [triesLeft] more tries the store cannot be opened any more. */
    data class OldWrong(val triesLeft: Int) : PinFault

    data object TooShort : PinFault

    data object TooSimple : PinFault

    data object SameAsOld : PinFault

    data object NotTheSame : PinFault

    /** Something else, by the code of the error. */
    data class Other(val code: String) : PinFault
}

/**
 * @property least how many digits the organisation asks for.
 * @property refused how often a [fault] was found: the next one may be the same, and is told all the same.
 */
@Immutable
data class ChangePinState(
    val least: Int = 6,
    val busy: Boolean = false,
    val fault: PinFault? = null,
    val refused: Int = 0
)

class ChangePinActions(
    val back: () -> Unit = {},
    /** All three in the digits 0 to 9, whichever were typed. */
    val change: (old: String, new: String, again: String) -> Unit = { _, _, _ -> }
)

@Composable
fun ChangePinScreen(state: ChangePinState, actions: ChangePinActions) {
    val scroll = rememberScrollState()
    val old = remember { TextFieldState() }
    val new = remember { TextFieldState() }
    val again = remember { TextFieldState() }
    val boxes = remember { List(3) { FocusRequester() } }
    val focus = LocalFocusManager.current
    val context = LocalContext.current
    val change = { if (!state.busy) actions.change(old.typed(), new.typed(), again.typed()) }
    LaunchedEffect(state.fault, state.refused, state.busy) {
        // No box can have the focus while the old PIN is tried.
        if (state.busy) return@LaunchedEffect
        if (state.fault is PinFault.OldWrong) old.clearText()
        val field = state.fault?.field
        if (field != null) {
            focus.leaveToBeHeard(context)
            boxes[field].requestFocus()
        } else if (state.fault != null) {
            scroll.scrollTo(0)
        }
    }
    DsScreen(
        { DsTopBar(words(R.string.collect_pin_change), leave = Leave.BACK, onLeave = actions.back) },
        scroll = scroll,
        actions = {
            DsActionArea {
                DsButton(
                    words(R.string.collect_pin_change),
                    change,
                    kind = ButtonKind.FILLED,
                    busy = state.busy
                )
            }
        },
        snackbars = LocalSnackbars.current
    ) {
        DsPage(scroll = scroll, gap = DsTokens.space24) {
            Column(verticalArrangement = Arrangement.spacedBy(DsTokens.space12)) {
                Text(words(R.string.collect_pin_change_intro, "n" to state.least), style = DsType.body)
                (state.fault as? PinFault.Other)?.let {
                    DsNotice(errorWords(it.code, triesAgain = false), tone = Tone.ERROR)
                }
            }
            PinField(old, R.string.collect_pin_now, state, 0, boxes[0])
            PinField(new, R.string.collect_pin_new, state, 1, boxes[1])
            PinField(again, R.string.collect_pin_again, state, 2, boxes[2], change)
        }
    }
}

@Composable
private fun PinField(
    text: TextFieldState,
    label: Int,
    state: ChangePinState,
    number: Int,
    focus: FocusRequester,
    onDone: (() -> Unit)? = null
) = DsSecretField(
    text,
    words(label),
    Modifier.focusRequester(focus),
    error = state.fault?.takeIf { it.field == number }?.shown(state.least),
    enabled = !state.busy,
    digits = true,
    action = if (onDone == null) ImeAction.Next else ImeAction.Done,
    onDone = onDone,
    input = ONLY_DIGITS
)

/** The field that a fault belongs to, from the top; null for none of them. */
private val PinFault.field: Int?
    get() = when (this) {
        PinFault.OldMissing, is PinFault.OldWrong -> 0
        PinFault.TooShort, PinFault.TooSimple, PinFault.SameAsOld -> 1
        PinFault.NotTheSame -> 2
        is PinFault.Other -> null
    }

@Composable
private fun PinFault.shown(least: Int): String = when (this) {
    PinFault.OldMissing -> words(R.string.collect_pin_empty)
    is PinFault.OldWrong -> words(R.string.collect_pin_wrong_left, "n" to triesLeft)
    PinFault.TooShort -> words(R.string.collect_pin_short_text, "n" to least)
    PinFault.TooSimple -> words(R.string.device_pin_too_simple)
    PinFault.SameAsOld -> words(R.string.collect_pin_same_as_old)
    PinFault.NotTheSame -> words(R.string.collect_pin_not_same)
    is PinFault.Other -> errorWords(code, triesAgain = false)
}

/** Bangla and English digits are the same digits. */
private val ONLY_DIGITS = InputTransformation {
    val typed = asCharSequence().toString()
    val digits = Formats.plainDigits(typed).filter { it in '0'..'9' }.take(64)
    if (digits != typed) replace(0, length, digits)
}

private fun TextFieldState.typed() = text.toString()
