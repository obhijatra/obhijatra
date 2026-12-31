// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import io.github.obhijatra.app.core.designsystem.ButtonKind
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsError
import io.github.obhijatra.app.core.designsystem.DsIconButton
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsLoading
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsPinPad
import io.github.obhijatra.app.core.designsystem.DsSaid
import io.github.obhijatra.app.core.designsystem.DsScreen
import io.github.obhijatra.app.core.designsystem.DsSheet
import io.github.obhijatra.app.core.designsystem.DsStatus
import io.github.obhijatra.app.core.designsystem.DsTopBar
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.RecordState
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.Language
import io.github.obhijatra.app.core.strings.LanguageChoice
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.errorWords
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words

data class UnlockState(
    val person: PersonName,
    /**
     * Everyone who can be chosen, [person] included. Stores that nobody can open any more, and those of people who
     * have a newer one on this phone, do not belong here.
     */
    val people: List<PersonName>,
    val entered: Int = 0,
    /** The store is being opened, which takes about a second. */
    val busy: Boolean = false,
    /** After a wrong PIN: how many tries are left. */
    val triesLeft: Int? = null,
    /**
     * How many tries wrong PINs from before have left, as long as no try on this screen has an answer. Perhaps it was
     * a child at home: the person must not find out by losing the last one.
     */
    val triesFromBefore: Int? = null,
    /** Milliseconds until the next try is allowed, counted down by whoever makes this state; 0 for now. */
    val waitMs: Long = 0,
    /** The code of any other error. */
    val problem: String? = null,
    /** There were too many wrong PINs: only a new code helps. */
    val pinLost: Boolean = false,
    /** The store does not open before there is news from the server. */
    val offlineTooLong: Boolean = false,
    /** The server is being asked for news. */
    val connecting: Boolean = false,
    /** What waits to be sent for [person]; it goes on being sent while the app is locked. */
    val unsent: Unsent? = null,
    /** Drafts that would be lost with the PIN. */
    val drafts: Int = 0,
    val emptied: Boolean = false
)

/** @property damaged the name is "", and nothing brings it back. */
data class PersonName(val id: String, val name: String, val site: String, val damaged: Boolean = false)

/** @property state one of ATTENTION, SENDING, OFFLINE and WAITING. */
data class Unsent(val count: Int, val state: RecordState)

interface UnlockActions {
    fun digit(digit: Int)

    fun erase()

    fun unlock()

    fun choose(person: String)

    /** With a new code: for one more person, or for one whose PIN is lost. */
    fun join()

    /** Asks the server for news now. */
    fun connect()

    fun language(language: Language)
}

/** From here on tries are counted down in words; before that the number would only frighten. */
internal const val FEW_TRIES = 5

private val UnlockState.fewFromBefore get() = triesFromBefore?.takeIf { it <= FEW_TRIES }

/** Asks who is there and for their PIN. */
@Composable
fun UnlockScreen(state: UnlockState, actions: UnlockActions) {
    var sheet by rememberSaveable { mutableStateOf<UnlockSheet?>(null) }
    val asksForPin = !state.pinLost && !state.offlineTooLong
    val isWarned = state.emptied || state.waitMs > 0 || state.fewFromBefore != null
    val scroll = keysInSight(readFirst = !asksForPin || isWarned)
    val who: @Composable () -> Unit = {
        Who(state.person, asksForPin, if (state.people.size > 1) ({ sheet = UnlockSheet.PEOPLE }) else null)
    }
    DsScreen(
        topBar = {
            DsTopBar(
                words(R.string.common_product_name),
                screen = words(
                    when {
                        state.pinLost -> R.string.collect_pin_lost
                        state.offlineTooLong -> R.string.collect_too_long
                        else -> R.string.android_pin_enter
                    }
                ),
                actions = {
                    // Where several people work, this is in the list of them.
                    if (state.people.size <= 1) {
                        DsIconButton(DsIcons.PersonAdd, words(R.string.collect_add_person), actions::join)
                    }
                    DsIconButton(
                        DsIcons.Translate,
                        words(R.string.common_language),
                        { sheet = UnlockSheet.LANGUAGE }
                    )
                }
            )
        },
        scroll = scroll
    ) {
        KeypadPage(scroll, {
            if (asksForPin) {
                // Right above the keys, where it is seen on a small phone too: a PIN of somebody else locks them out.
                who()
                Keys(state, actions) { sheet = it }
            }
        }) {
            if (state.emptied) EmptiedNotice()
            if (!asksForPin) {
                who()
                if (state.pinLost) PinLost(actions::join) else TooLongOffline(state, actions::connect)
            }
            state.unsent?.let { StillSending(it) }
        }
    }
    val close = { sheet = null }
    when (sheet) {
        UnlockSheet.LANGUAGE -> LanguageSheet(LanguageChoice.shown(LocalContext.current), {
            // Closed first, because Android builds the screen again in the other language, sheet included.
            close()
            actions.language(it)
        }, close)

        UnlockSheet.PEOPLE -> PeopleSheet(state.people, state.person.id, {
            close()
            actions.choose(it)
        }, actions::join, close)

        UnlockSheet.FORGOTTEN -> ForgottenSheet(state.drafts, actions::join, close)

        null -> Unit
    }
}

private enum class UnlockSheet { LANGUAGE, PEOPLE, FORGOTTEN }

@Composable
private fun ColumnScope.Keys(state: UnlockState, actions: UnlockActions, onSheet: (UnlockSheet) -> Unit) {
    PinMessage(state)
    DsPinPad(
        state.entered,
        actions::digit,
        actions::erase,
        Modifier.padding(top = DsTokens.space4),
        length = LEAST_DIGITS,
        enabled = !state.busy && state.waitMs == 0L,
        wrong = state.triesLeft != null && state.entered == 0,
        confirm = words(R.string.collect_unlock),
        onConfirm = actions::unlock
    )
    DsButton(words(R.string.collect_pin_forgotten), { onSheet(UnlockSheet.FORGOTTEN) }, kind = ButtonKind.QUIET)
}

/** Above the keys: what to do, what goes on, or what was wrong. */
@Composable
private fun PinMessage(state: UnlockState) {
    when {
        state.busy -> PinBusy()

        state.problem != null -> DsError(errorWords(state.problem, triesAgain = false))

        state.triesLeft != null -> DsError(
            if (state.triesLeft > FEW_TRIES) {
                words(R.string.collect_pin_wrong)
            } else {
                words(R.string.collect_pin_wrong_left, "n" to state.triesLeft)
            }
        )

        else -> Text(
            words(R.string.android_pin_enter),
            Modifier.semantics { heading() },
            textAlign = TextAlign.Center,
            style = DsType.title
        )
    }
    val few = state.fewFromBefore
    if (few != null && !state.busy) {
        DsNotice(words(R.string.android_pin_tries_left, "n" to few), tone = Tone.WARNING)
    }
    if (state.waitMs > 0) {
        val wait = words(R.string.collect_pin_wait_left, "time" to formats().clock(state.waitMs))
        Box {
            Text(wait, color = Ds.colours.muted, textAlign = TextAlign.Center, style = DsType.body)
            // As it begins, and not each second: whoever wants to know how long it still takes touches the words.
            DsSaid(remember { wait }, Modifier.align(Alignment.BottomEnd))
        }
    }
}

@Composable
internal fun PinBusy() = DsLoading(words(R.string.common_working))

@Composable
private fun PinLost(onJoin: () -> Unit) {
    DsNotice(words(R.string.collect_pin_lost_text), tone = Tone.ERROR, heading = words(R.string.collect_pin_lost))
    DsButton(words(R.string.collect_enter_code), onJoin, kind = ButtonKind.FILLED, wide = true)
}

@Composable
private fun TooLongOffline(state: UnlockState, onConnect: () -> Unit) {
    DsNotice(
        words(R.string.collect_too_long_text),
        tone = Tone.WARNING,
        heading = words(R.string.collect_too_long)
    )
    if (state.problem != null && !state.connecting) DsError(errorWords(state.problem, triesAgain = false))
    DsButton(
        words(R.string.collect_connect_now),
        onConnect,
        kind = ButtonKind.FILLED,
        busy = state.connecting,
        wide = true
    )
}

@Composable
private fun StillSending(unsent: Unsent) {
    val line = when (unsent.state) {
        RecordState.ATTENTION -> R.string.collect_line_attention
        RecordState.SENDING -> R.string.collect_line_sending
        RecordState.OFFLINE -> R.string.collect_line_offline_waiting
        else -> R.string.collect_line_waiting
    }
    Column(verticalArrangement = Arrangement.spacedBy(DsTokens.space4)) {
        DsStatus(unsent.state, text = words(line, "n" to unsent.count))
        if (unsent.state != RecordState.OFFLINE) {
            Text(words(R.string.collect_locked_sending), color = Ds.colours.muted, style = DsType.caption)
        }
    }
}

/** Nobody can help with a lost PIN, and that has to be said before somebody loses a day over it. */
@Composable
private fun ForgottenSheet(drafts: Int, onJoin: () -> Unit, onDismiss: () -> Unit) {
    DsSheet(
        words(R.string.collect_pin_forgotten),
        onDismiss,
        actions = {
            DsButton(words(R.string.common_back), onDismiss)
            DsButton(words(R.string.collect_enter_code), onJoin, kind = ButtonKind.FILLED)
        }
    ) {
        Text(words(R.string.collect_forgotten_nobody))
        Text(words(R.string.collect_forgotten_what))
        if (drafts > 0) {
            DsNotice(words(R.string.collect_forgotten_drafts, "n" to drafts), tone = Tone.WARNING)
        }
    }
}
