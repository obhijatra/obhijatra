// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import android.content.Context
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import io.github.obhijatra.app.core.designsystem.ButtonKind
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsActionArea
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsDialog
import io.github.obhijatra.app.core.designsystem.DsIcon
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.errorWords
import io.github.obhijatra.app.core.strings.words

/**
 * @property drafts how many of them would be lost, and [sent] how many records that the server has would only go from
 * this phone. Null until they are counted.
 * @property unsent finished records that the server does not have. While there are any, nobody can leave.
 * @property attention those of them that are sent only once the person has done something about them.
 * @property sending they are being sent because the person asked for it.
 * @property leaving the person is being removed.
 * @property problem the code of why that did not work, or null.
 */
@Immutable
data class LeaveState(
    val person: String,
    val site: String,
    val drafts: Int? = 0,
    val sent: Int? = 0,
    val unsent: Int = 0,
    val attention: Int = 0,
    val sending: Boolean = false,
    val leaving: Boolean = false,
    val problem: String? = null
) {
    /** A record may have been finished, or refused, since [unsent] was counted. */
    val mustSend: Boolean get() = unsent > 0 || problem == UNSENT

    /** Sending would change nothing: each of them waits for the person. */
    val mustLook: Boolean get() = attention > 0 && attention == unsent
}

/** The error of a store that nobody may leave yet. */
private const val UNSENT = "unsent_records"

/** @property leave is called once the person has confirmed it. */
class LeaveActions(
    val back: () -> Unit = {},
    val sendNow: () -> Unit = {},
    val toOutbox: () -> Unit = {},
    val leave: () -> Unit = {}
)

/** Takes one person and everything of theirs off this phone. */
@Composable
fun LeaveScreen(state: LeaveState, actions: LeaveActions) {
    val scroll = rememberLazyListState()
    var asked by remember { mutableStateOf(false) }
    UpFor(state.problem, scroll)
    SubScreen(
        words(R.string.collect_leave),
        actions.back,
        scroll,
        actions = { Foot(state, actions) { asked = true } }
    ) {
        RowsPage(scroll) {
            // How many are unsent says more than that some are.
            if (state.problem != null && !(state.problem == UNSENT && state.unsent > 0)) {
                part("problem") { DsNotice(errorWords(state.problem, triesAgain = false), tone = Tone.ERROR) }
            }
            if (state.unsent > 0) {
                part("unsent") {
                    DsNotice(
                        words(R.string.collect_leave_unsent_text, "n" to state.unsent),
                        tone = Tone.WARNING,
                        heading = words(R.string.collect_leave_unsent, "n" to state.unsent)
                    )
                }
            }
            if (state.attention > 0) {
                part("attention") {
                    DsNotice(words(R.string.collect_line_attention, "n" to state.attention), tone = Tone.ERROR)
                }
            }
            part("intro") {
                val values = arrayOf<Pair<String, Any>>("name" to state.person, "site" to state.site)
                Text(words(R.string.collect_leave_intro, *values), style = DsType.body)
            }
            part("lost") {
                if (state.drafts != null) {
                    Lost(DsIcons.EditNote, words(R.string.collect_leave_drafts, "n" to state.drafts))
                }
                if (state.sent != null) {
                    Lost(DsIcons.Outbox, words(R.string.collect_leave_sent, "n" to state.sent))
                }
                Lost(DsIcons.Key, words(R.string.collect_leave_again))
            }
        }
    }
    if (asked) {
        DsDialog(
            words(R.string.collect_leave_ask, "name" to state.person),
            words(R.string.collect_leave_yes),
            onConfirm = {
                asked = false
                actions.leave()
            },
            onDismiss = { asked = false },
            text = if (state.drafts == null || state.sent == null) {
                null
            } else {
                words(R.string.collect_leave_text, "drafts" to state.drafts, "sent" to state.sent)
            },
            dangerous = true
        )
    }
}

@Composable
private fun Lost(icon: DsIcon, text: String) =
    Row(Modifier.padding(vertical = DsTokens.space4), Arrangement.spacedBy(DsTokens.space16)) {
        DsIcon(icon, colour = Ds.colours.muted)
        Column(Modifier.weight(1f)) { Text(text, style = DsType.body) }
    }

@Composable
private fun Foot(state: LeaveState, actions: LeaveActions, onLeave: () -> Unit) = DsActionArea {
    if (state.mustLook) {
        DsButton(
            words(R.string.collect_handed_in_back),
            actions.toOutbox,
            kind = ButtonKind.FILLED,
            icon = DsIcons.Outbox
        )
    } else if (state.mustSend) {
        DsButton(
            words(R.string.collect_send_now),
            actions.sendNow,
            kind = ButtonKind.FILLED,
            icon = DsIcons.Send,
            busy = state.sending
        )
    } else {
        DsButton(
            words(R.string.collect_leave_yes),
            onLeave,
            kind = ButtonKind.DANGER,
            icon = DsIcons.Logout,
            // Nobody decides before they can see what is lost, unless that cannot be read any more.
            enabled = (state.drafts != null && state.sent != null) || state.problem != null,
            busy = state.leaving
        )
    }
}

/** What to say in a snackbar when somebody is gone. */
fun Context.personRemoved(name: String): String = words(R.string.collect_left, "name" to name)
