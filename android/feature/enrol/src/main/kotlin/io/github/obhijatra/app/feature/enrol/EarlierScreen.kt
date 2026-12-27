// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.input.InputTransformation
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.semantics.semantics
import io.github.obhijatra.app.core.designsystem.ButtonKind
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsActionArea
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsCard
import io.github.obhijatra.app.core.designsystem.DsEmpty
import io.github.obhijatra.app.core.designsystem.DsHeading
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsPage
import io.github.obhijatra.app.core.designsystem.DsProgress
import io.github.obhijatra.app.core.designsystem.DsScreen
import io.github.obhijatra.app.core.designsystem.DsSecretField
import io.github.obhijatra.app.core.designsystem.DsTopBar
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.Leave
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.DateStyle
import io.github.obhijatra.app.core.strings.Formats
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.errorWords
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words

data class EarlierState(
    /** What was left on this phone; null when nothing is. If there are several, the first. */
    val left: LeftBehind?,
    val stage: EarlierStage,
    /** The PIN of that time. It lives as long as the screen and never goes into the phone's saved state. */
    val pin: TextFieldState,
    /** The code of an error that is about the PIN: "wrong_pin", "pin_wait", "pin_locked". */
    val wrongPin: String? = null,
    /** The code of any other error. */
    val problem: String? = null,
    val busy: Boolean = false,
    /** How much has been brought over; null while nothing is being moved. */
    val moved: Moved? = null,
    /** False until the phone has looked. That nothing is left is said only after that. */
    val looked: Boolean = true
) {
    /** After too many wrong PINs, just now or long ago, no PIN opens the drafts any more. */
    internal val isLocked get() = wrongPin == "pin_locked" || (left != null && !left.canOpen && left.drafts > 0)
}

/** What somebody made on this phone before joining again. [name] is "" when the office had it wiped. */
data class LeftBehind(
    val name: String,
    /** Finished records that wait, and the days on which the first and the last of them were finished. */
    val waiting: Int,
    val finishedFrom: Long,
    val finishedTo: Long,
    val drafts: Int,
    /** False when the old store can be opened by nobody any more, so that no PIN is asked for. */
    val canOpen: Boolean,
    /** How many tries wrong PINs have left, just now or long ago; null when there were none. */
    val triesLeft: Int? = null
)

data class Moved(val part: Int, val whole: Int)

enum class EarlierStage {
    /** The server did not know who this was, so the person has to say. */
    WHO,
    PIN,

    /** The PIN is forgotten, or no PIN opens the store. */
    WITHOUT_PIN
}

interface EarlierActions {
    /** Decides later; nothing is lost by that. */
    fun later()

    fun itIsMe()

    fun itIsSomebodyElse()

    /** Opens the old store with the PIN and brings everything over. */
    fun bring()

    fun forgotten()

    fun remembered()

    /** Without the PIN: the finished records go to the office, and the drafts stay where they are. */
    fun bringFinished()
}

/**
 * Whoever joined again finds here what they had before. Only they can say that it is theirs, and only the PIN of that
 * time opens the drafts.
 */
@Composable
fun EarlierScreen(state: EarlierState, actions: EarlierActions) {
    val scroll = rememberScrollState()
    val left = state.left
    val later = { if (!state.busy) actions.later() }
    LaunchedEffect(state.problem) { if (state.problem != null) scroll.scrollTo(0) }
    BackHandler(onBack = later)
    DsScreen(
        // While things are being moved there is nothing to press, so nothing looks as if there were.
        topBar = {
            DsTopBar(
                words(R.string.collect_earlier),
                leave = if (state.moved == null) Leave.BACK else null,
                onLeave = later
            )
        },
        scroll = scroll,
        actions = if (left == null || state.moved != null) {
            null
        } else {
            { DsActionArea { Buttons(state, left, actions) } }
        }
    ) {
        DsPage(scroll = scroll) {
            when {
                !state.looked -> if (state.problem != null) {
                    DsNotice(errorWords(state.problem, triesAgain = false), tone = Tone.ERROR)
                    ToForms(actions)
                }

                left == null && state.isLocked -> {
                    Locked()
                    ToForms(actions)
                }

                left == null -> DsEmpty(
                    words(R.string.collect_earlier_none),
                    text = words(R.string.collect_earlier_none_text),
                    icon = DsIcons.CheckCircle,
                    action = words(R.string.collect_to_forms),
                    onAction = actions::later
                )

                state.moved != null -> Moving(state.moved, left)

                else -> Left(state, left, actions)
            }
        }
    }
}

/** Drafts are lost with the PIN, so nobody may read here that everything is in the app. */
@Composable
private fun Locked() = DsNotice(words(R.string.android_earlier_locked), tone = Tone.ERROR)

@Composable
private fun ToForms(actions: EarlierActions) =
    DsButton(words(R.string.collect_to_forms), actions::later, kind = ButtonKind.FILLED)

@Composable
private fun ColumnScope.Moving(moved: Moved, left: LeftBehind) {
    DsProgress(
        words(R.string.collect_earlier_moving),
        if (moved.whole > 0) moved.part.toFloat() / moved.whole else null,
        amount = words(R.string.collect_part_of, "part" to moved.part, "whole" to moved.whole)
    )
    Facts(left)
}

@Composable
private fun ColumnScope.Left(state: EarlierState, left: LeftBehind, actions: EarlierActions) {
    if (state.problem != null) DsNotice(errorWords(state.problem, triesAgain = false), tone = Tone.ERROR)
    if (state.isLocked) Locked()
    // With a store that is locked for good nobody can go on.
    if (!state.isLocked) Text(words(R.string.collect_earlier_intro))
    Facts(left)
    when (state.stage) {
        EarlierStage.WHO -> Column(verticalArrangement = Arrangement.spacedBy(DsTokens.space4)) {
            DsHeading(words(R.string.collect_earlier_who))
            Text(words(R.string.collect_earlier_who_text))
        }

        EarlierStage.PIN -> {
            if (left.triesLeft != null && left.triesLeft <= FEW_TRIES) {
                DsNotice(words(R.string.android_earlier_tries_left, "n" to left.triesLeft), tone = Tone.WARNING)
            }
            OldPin(state, actions)
        }

        EarlierStage.WITHOUT_PIN -> when {
            left.canOpen && left.waiting == 0 -> R.string.collect_earlier_nothing
            left.canOpen -> R.string.collect_earlier_without_pin
            left.waiting > 0 -> R.string.android_earlier_only_finished
            else -> null
        }?.let { Text(words(it)) }
    }
    if (state.stage == EarlierStage.WITHOUT_PIN && left.canOpen) {
        DsButton(words(R.string.collect_earlier_remember), actions::remembered, enabled = !state.busy)
    }
    DsButton(
        words(R.string.collect_earlier_later),
        actions::later,
        // Its words stand in line with the text above.
        Modifier.offset(x = -DsTokens.space12),
        ButtonKind.QUIET,
        enabled = !state.busy
    )
}

@Composable
private fun OldPin(state: EarlierState, actions: EarlierActions) {
    val focus = remember { FocusRequester() }
    // Also brings the field, and what is wrong with it, into sight.
    LaunchedEffect(state.wrongPin, state.busy) {
        if (state.wrongPin != null && !state.busy) focus.requestFocus()
    }
    DsSecretField(
        state.pin,
        words(R.string.collect_earlier_pin),
        Modifier.focusRequester(focus),
        hint = words(R.string.collect_earlier_pin_hint),
        // That a store is locked for good is said above. What stands here then is another one.
        error = state.wrongPin?.takeIf { !state.isLocked }?.let { errorWords(it) },
        enabled = !state.busy,
        digits = true,
        onDone = actions::bring,
        input = OnlyDigits
    )
}

/** On the left what puts it off, on the right what goes on. */
@Composable
private fun Buttons(state: EarlierState, left: LeftBehind, actions: EarlierActions) {
    when (state.stage) {
        EarlierStage.WHO -> {
            DsButton(words(R.string.collect_earlier_not_me), actions::itIsSomebodyElse, enabled = !state.busy)
            DsButton(
                words(R.string.collect_earlier_me),
                actions::itIsMe,
                kind = ButtonKind.FILLED,
                busy = state.busy
            )
        }

        EarlierStage.PIN -> {
            DsButton(words(R.string.collect_pin_forgotten), actions::forgotten, enabled = !state.busy)
            DsButton(
                words(R.string.collect_earlier_bring),
                actions::bring,
                kind = ButtonKind.FILLED,
                enabled = state.pin.text.isNotEmpty(),
                busy = state.busy
            )
        }

        EarlierStage.WITHOUT_PIN -> DsButton(
            words(
                when {
                    left.waiting > 0 -> R.string.collect_earlier_bring_finished
                    left.canOpen -> R.string.collect_earlier_leave
                    else -> R.string.collect_to_forms
                }
            ),
            actions::bringFinished,
            kind = ButtonKind.FILLED,
            busy = state.busy
        )
    }
}

@Composable
private fun Facts(left: LeftBehind) {
    val formats = formats()
    DsCard {
        if (left.name.isNotEmpty()) Fact(words(R.string.collect_earlier_name), left.name)
        val days = if (left.waiting == 0) {
            null
        } else {
            words(
                R.string.collect_earlier_when,
                "from" to formats.date(left.finishedFrom, DateStyle.SHORT),
                "to" to formats.date(left.finishedTo, DateStyle.SHORT)
            )
        }
        Fact(words(R.string.collect_waiting), formats.number(left.waiting), days)
        Fact(words(R.string.collect_drafts), formats.number(left.drafts))
    }
}

/** The name on the left and the value on the right, or below it where there is no room. */
@Composable
private fun Fact(name: String, value: String, more: String? = null) {
    Column(Modifier.fillMaxWidth().semantics(mergeDescendants = true) {}) {
        FlowRow(Modifier.fillMaxWidth(), Arrangement.SpaceBetween) {
            Text(name, Modifier.padding(end = DsTokens.space12), color = Ds.colours.muted)
            Text(value, style = DsType.body.copy(fontWeight = DsTokens.weightStrong))
        }
        if (more != null) Text(more, color = Ds.colours.muted, style = DsType.caption)
    }
}

/** A PIN is digits, and those of Bangla are the same as the others. */
internal val OnlyDigits = InputTransformation {
    val typed = asCharSequence().toString()
    val digits = Formats.plainDigits(typed).filter { it in '0'..'9' }.take(MOST_DIGITS)
    if (digits != typed) replace(0, length, digits)
}

/** Longer than anybody types; it only keeps a stuck key from filling the memory. */
internal const val MOST_DIGITS = 64
