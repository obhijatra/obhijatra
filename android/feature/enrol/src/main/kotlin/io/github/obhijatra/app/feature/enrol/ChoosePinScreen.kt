// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.height
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import io.github.obhijatra.app.core.designsystem.ButtonKind
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsActionArea
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsDialog
import io.github.obhijatra.app.core.designsystem.DsError
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsScreen
import io.github.obhijatra.app.core.designsystem.DsTopBar
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.Leave
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.errorWords
import io.github.obhijatra.app.core.strings.words

data class ChoosePinState(
    val step: Step,
    /** The name under which the server knows the person. */
    val name: String,
    val stage: PinStage = PinStage.WHY,
    /** The fewest digits that are allowed: 6, until the organisation's own rules have arrived. */
    val least: Int = LEAST_DIGITS,
    /** How many digits have been entered in this stage; which ones the screen need not know. */
    val entered: Int = 0,
    val fault: PinFault? = null,
    /** The store is being made, which takes a second or two. */
    val busy: Boolean = false,
    /** The code of an error while the store was made. */
    val problem: String? = null
)

enum class PinStage {
    /** What the PIN is for, before the keys appear. */
    WHY,
    NEW,
    AGAIN
}

enum class PinFault { TOO_SHORT, TOO_SIMPLE, NOT_THE_SAME }

const val LEAST_DIGITS = 6

interface ChoosePinActions {
    /** Has read what the PIN is for. */
    fun begin()

    fun digit(digit: Int)

    fun erase()

    /** The key that ends a PIN, in both stages. */
    fun enter()

    /** Forgets both PINs: back to the first stage with keys. */
    fun startOver()

    /** Back to [PinStage.WHY]. */
    fun back()

    /** Gives up the place on the server; the person has confirmed that. */
    fun stopJoining()
}

/** The end of joining. From here on everything is encrypted with a key that only this PIN opens. */
@Composable
fun ChoosePinScreen(state: ChoosePinState, actions: ChoosePinActions) {
    var asksToStop by rememberSaveable { mutableStateOf(false) }
    if (state.stage == PinStage.WHY) {
        WhyPin(state, actions::begin) { asksToStop = true }
    } else {
        EnterNewPin(state, actions)
    }
    if (asksToStop) {
        DsDialog(
            words(R.string.collect_join_stop),
            words(R.string.collect_join_stop_yes),
            {
                // Closed first: if it does not work, the page says why.
                asksToStop = false
                actions.stopJoining()
            },
            { asksToStop = false },
            text = words(R.string.collect_join_stop_text),
            // "Cancel" could mean the joining as well.
            dismiss = words(R.string.common_continue),
            dangerous = true
        )
    }
}

@Composable
private fun WhyPin(state: ChoosePinState, onBegin: () -> Unit, onStop: () -> Unit) {
    // The code has been used, so going back means giving up.
    BackHandler(onBack = onStop)
    StepPage(
        state.step,
        words(R.string.collect_welcome, "name" to state.name),
        null,
        {
            DsActionArea {
                DsButton(words(R.string.collect_join_stop_yes), onStop)
                DsButton(words(R.string.collect_pin_choose), onBegin, kind = ButtonKind.FILLED)
            }
        }
    ) {
        if (state.problem != null) DsNotice(errorWords(state.problem, triesAgain = false), tone = Tone.ERROR)
        Text(words(R.string.collect_pin_why))
        Column(verticalArrangement = Arrangement.spacedBy(DsTokens.space12)) {
            Advice(words(R.string.collect_pin_advice_length, "n" to state.least))
            Advice(words(R.string.collect_pin_advice_guess))
            Advice(words(R.string.collect_pin_advice_tell))
        }
        DsNotice(words(R.string.collect_pin_no_reset), tone = Tone.WARNING)
    }
}

@Composable
private fun Advice(text: String) {
    Row(horizontalArrangement = Arrangement.spacedBy(DsTokens.space12)) {
        Text("•", Modifier.clearAndSetSemantics {}, color = Ds.colours.primary)
        Text(text, Modifier.weight(1f))
    }
}

@Composable
private fun EnterNewPin(state: ChoosePinState, actions: ChoosePinActions) {
    val again = state.stage == PinStage.AGAIN
    val scroll = keysInSight(readFirst = state.problem != null)
    val back = { if (!state.busy) if (again) actions.startOver() else actions.back() }
    val heading = words(if (again) R.string.collect_pin_again else R.string.collect_pin_new)
    BackHandler(onBack = back)
    DsScreen(
        topBar = { DsTopBar(state.step.text(), screen = heading, leave = Leave.BACK, onLeave = back) },
        scroll = scroll
    ) {
        KeypadPage(scroll, entryOf(state, actions), {
            Text(
                heading,
                // Whoever has just entered a PIN has to notice that it is asked for once more.
                (if (again) Modifier.broughtInSight() else Modifier).semantics { heading() },
                textAlign = TextAlign.Center,
                style = DsType.title
            )
            NewPinMessage(state)
        }, {
            if (again) {
                DsButton(
                    words(R.string.android_pin_start_over),
                    actions::startOver,
                    kind = ButtonKind.QUIET,
                    enabled = !state.busy
                )
            } else {
                // The keys must not move between the first time and the second.
                Spacer(Modifier.height(DsTokens.sizeTargetMin))
            }
        })
    }
}

@Composable
private fun entryOf(state: ChoosePinState, actions: ChoosePinActions) = PinEntry(
    state.entered,
    state.least,
    enabled = !state.busy,
    wrong = state.fault != null && state.entered == 0,
    confirm = words(if (state.stage == PinStage.AGAIN) R.string.collect_pin_save else R.string.common_continue),
    actions::digit,
    actions::erase,
    actions::enter
)

/** Between the heading and the dots: the rule, what goes on, or what was wrong. */
@Composable
private fun NewPinMessage(state: ChoosePinState) {
    when {
        state.busy -> PinBusy()

        state.problem != null -> DsNotice(errorWords(state.problem, triesAgain = false), tone = Tone.ERROR)

        state.fault != null -> DsError(state.fault.text(state.least), Modifier.broughtInSight())

        state.stage == PinStage.NEW -> Text(
            words(R.string.collect_pin_advice_length, "n" to state.least),
            color = Ds.colours.muted,
            textAlign = TextAlign.Center,
            style = DsType.body
        )
    }
}

@Composable
private fun PinFault.text(least: Int): String = when (this) {
    // The number in the general words is the usual one.
    PinFault.TOO_SHORT ->
        if (least == LEAST_DIGITS) {
            words(R.string.device_pin_too_short)
        } else {
            words(R.string.collect_pin_short_text, "n" to least)
        }

    PinFault.TOO_SIMPLE -> words(R.string.device_pin_too_simple)

    PinFault.NOT_THE_SAME -> words(R.string.collect_pin_not_same)
}
