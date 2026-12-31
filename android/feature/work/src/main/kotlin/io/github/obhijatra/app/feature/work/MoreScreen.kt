// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import io.github.obhijatra.app.core.designsystem.DsHeading
import io.github.obhijatra.app.core.designsystem.DsIcon
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsRow
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.feature.work.WorkPlace.Main

/**
 * @property person the name of whoever is working, and [site] the name of their organisation.
 * @property lists some form uses a shared list.
 * @property earlier something is left from before the person joined again.
 * @property others somebody else uses this phone too.
 */
@Immutable
data class MoreState(
    val person: String,
    val site: String,
    val lists: Boolean = false,
    val earlier: Boolean = false,
    val others: Boolean = false
)

private class Line(val title: Int, val note: Int, val icon: DsIcon, val onClick: () -> Unit)

/** Everything that few people need every day. */
@Composable
fun MoreScreen(state: MoreState, frame: Frame, actions: FrameActions) {
    val scroll = rememberLazyListState()
    MainScreen(Main.MORE, frame, actions, scroll) {
        RowsPage(scroll) {
            part("who", below = DsTokens.space8) {
                Quiet(words(R.string.collect_more_intro, "name" to state.person, "site" to state.site))
            }
            lines(state.places(actions.go), frame.unread)
            part("device", below = DsTokens.space4, above = DsTokens.space24) {
                DsHeading(words(R.string.collect_this_device))
            }
            lines(state.thisPhone(actions))
        }
    }
}

private fun MoreState.places(go: (WorkPlace) -> Unit) = listOfNotNull(
    Line(R.string.collect_messages, R.string.collect_messages_note, DsIcons.Mail) { go(WorkPlace.Messages) },
    Line(R.string.collect_lists, R.string.collect_lists_note, DsIcons.Table) { go(WorkPlace.Lists) }
        .takeIf { lists },
    Line(R.string.collect_earlier, R.string.collect_earlier_note, DsIcons.History) { go(WorkPlace.Earlier) }
        .takeIf { earlier },
    Line(R.string.collect_settings, R.string.collect_settings_note, DsIcons.Settings) { go(WorkPlace.Settings) },
    Line(R.string.collect_about, R.string.collect_about_note, DsIcons.Info) { go(WorkPlace.About) }
)

private fun MoreState.thisPhone(actions: FrameActions) = listOf(
    Line(
        if (others) R.string.collect_lock_or_change else R.string.collect_lock_now,
        if (others) R.string.collect_lock_or_change_note else R.string.collect_lock_note,
        DsIcons.Lock,
        actions.lock
    ),
    Line(R.string.collect_add_person, R.string.collect_add_person_note, DsIcons.GroupAdd) {
        actions.go(WorkPlace.Join)
    },
    Line(R.string.collect_leave, R.string.collect_leave_note, DsIcons.Logout) { actions.go(WorkPlace.Leave) }
)

/** @param unread how many messages are new, said on the line of the messages. */
private fun LazyListScope.lines(lines: List<Line>, unread: Int = 0) =
    rows(lines, { it.title.toString() }, BESIDE_SIGN) { line ->
        val new = unread > 0 && line.title == R.string.collect_messages
        DsRow(
            words(line.title),
            supporting = if (new) words(R.string.collect_unread_count, "n" to unread) else words(line.note),
            icon = if (new) DsIcons.MarkEmailUnread else line.icon,
            onClick = line.onClick
        )
    }
