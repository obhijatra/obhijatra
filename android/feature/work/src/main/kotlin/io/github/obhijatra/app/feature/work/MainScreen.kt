// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import androidx.compose.foundation.gestures.ScrollableState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsBottomBar
import io.github.obhijatra.app.core.designsystem.DsIcon
import io.github.obhijatra.app.core.designsystem.DsIconButton
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsScreen
import io.github.obhijatra.app.core.designsystem.DsStatusButton
import io.github.obhijatra.app.core.designsystem.DsTopBar
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.Place
import io.github.obhijatra.app.core.designsystem.RecordState
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.feature.work.WorkPlace.Main
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.conflate
import kotlinx.coroutines.flow.drop

/**
 * What stands around each of the four main screens.
 *
 * @property unread messages from the office that nobody has opened yet.
 */
@Immutable
data class Frame(val sending: Sending = Sending(), val sendNow: SendNow = SendNow(), val unread: Int = 0)

/**
 * @property sendNow is given whether large files may go over mobile data this once.
 * @property networkOpened the person has let the app into the network of the server; see [Sending.networkClosed].
 */
class FrameActions(
    val go: (WorkPlace) -> Unit = {},
    val lock: () -> Unit = {},
    val sendNow: (overMobileData: Boolean) -> Unit = {},
    val networkOpened: () -> Unit = {}
)

/** One of the four main screens: how sending goes and a lock at the top, the way to the other three at the foot. */
@Composable
internal fun MainScreen(
    place: Main,
    frame: Frame,
    actions: FrameActions,
    scroll: ScrollableState,
    content: @Composable () -> Unit
) {
    DsScreen(
        {
            DsTopBar(
                words(place.label),
                actions = { DsIconButton(DsIcons.Lock, words(R.string.collect_lock_now), actions.lock) },
                status = { SyncLine(frame, actions) }
            )
        },
        scroll = scroll,
        bottomBar = {
            DsBottomBar(Main.entries.map { it.inBar(frame) }, place.ordinal, { actions.go(Main.entries[it]) })
        },
        snackbars = LocalSnackbars.current
    ) { content() }
}

private val Main.label: Int
    get() = when (this) {
        Main.FORMS -> R.string.collect_forms
        Main.DRAFTS -> R.string.collect_drafts
        Main.OUTBOX -> R.string.collect_outbox
        Main.MORE -> R.string.collect_more
    }

@Composable
private fun Main.inBar(frame: Frame): Place {
    val (drafts, unsent) = frame.sending.drafts to frame.sending.unsent
    return when (this) {
        Main.FORMS -> Place(words(label), DsIcons.Description)
        Main.DRAFTS -> counted(DsIcons.EditNote, drafts, R.string.collect_drafts_count)
        Main.OUTBOX -> counted(DsIcons.Outbox, unsent, R.string.collect_unsent_count)
        Main.MORE -> counted(DsIcons.MoreHoriz, frame.unread, R.string.collect_unread_count)
    }
}

@Composable
private fun Main.counted(icon: DsIcon, count: Int, countLabel: Int) =
    Place(words(label), icon, count, words(countLabel, "n" to count))

/** Is everything sent? Pressing it tells more. */
@Composable
private fun SyncLine(frame: Frame, actions: FrameActions) {
    var open by rememberSaveable { mutableStateOf(false) }
    val line = speaker().standing(frame.sending)
    val more = words(R.string.collect_sync_more)
    FlowRow(
        horizontalArrangement = Arrangement.spacedBy(DsTokens.space12),
        itemVerticalAlignment = Alignment.CenterVertically
    ) {
        DsStatusButton(
            line.text,
            { open = true },
            Modifier.semantics { onClick(more, null) },
            tone = line.state.lineTone(),
            icon = line.state.lineIcon()
        )
        if (line.state == RecordState.SENT) {
            Text(
                formats().ago(frame.sending.lastSync, maxOf(rememberNow(), frame.sending.lastSync)),
                color = Ds.colours.muted,
                style = DsType.caption
            )
        }
    }
    Announcer(line.text)
    if (open) SyncSheet(frame, actions, onDismiss = { open = false })
}

/** Only what needs the person or is going on has a colour: that all is sent is as ordinary as waiting. */
private fun RecordState.lineTone(): Tone = when (this) {
    RecordState.ATTENTION -> Tone.ERROR
    RecordState.SENDING -> Tone.INFO
    else -> Tone.NEUTRAL
}

private fun RecordState.lineIcon(): DsIcon = when (this) {
    RecordState.ATTENTION -> DsIcons.Warning
    RecordState.SENDING -> DsIcons.Sync
    RecordState.SENT -> DsIcons.CloudDone
    RecordState.OFFLINE -> DsIcons.CloudOff
    else -> DsIcons.Schedule
}

/** Reads out how sending goes when it changes, at most every ten seconds: the line alone would talk all the time. */
@Composable
private fun Announcer(line: String) {
    val newest by rememberUpdatedState(line)
    var said by remember { mutableStateOf("") }
    LaunchedEffect(Unit) {
        snapshotFlow { newest }.drop(1).conflate().collect {
            delay(1_000)
            said = newest
            delay(9_000)
        }
    }
    if (said.isEmpty()) return
    // Android is not given what has no size.
    Box(
        Modifier.size(1.dp).semantics {
            liveRegion = LiveRegionMode.Polite
            contentDescription = said
        }
    )
}
