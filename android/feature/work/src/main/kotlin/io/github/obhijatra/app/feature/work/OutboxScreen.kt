// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsCard
import io.github.obhijatra.app.core.designsystem.DsEmpty
import io.github.obhijatra.app.core.designsystem.DsHeading
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsProgressLine
import io.github.obhijatra.app.core.designsystem.DsRow
import io.github.obhijatra.app.core.designsystem.DsStatus
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.RecordState
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.DateStyle
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words

/**
 * @property unseen records that were finished before the person joined again, or by somebody whose store was
 * emptied: they are sent, but nobody can open them here.
 */
@Immutable
data class OutboxPage(val records: List<RecordItem> = emptyList(), val unseen: Int = 0)

/** Everything that is finished: what needs the person, what waits, and what the server has. */
@Composable
fun OutboxScreen(page: Loaded<OutboxPage>, frame: Frame, actions: FrameActions, onRetry: () -> Unit = {}) {
    val scroll = rememberLazyListState()
    val now = rememberNow()
    var drawn by rememberSaveable { mutableIntStateOf(30) }
    val here = page.orNull()
    val search = remember { TextFieldState() }
    val typed = search.text.toString()
    val speaker = speaker()
    val found = remember(here, typed, speaker) {
        here?.records.orEmpty().filter { speaker.matches(it.title, it.form, typed) }
    }
    val sorted = remember(found) { Stage.entries.associateWith { found.at(it) } }
    var asking by rememberSaveable { mutableStateOf(false) }
    // Large files would go on waiting for Wi-Fi without a word, so the person is asked about mobile data first.
    val held = frame.sending.filesHeld && frame.sending.connection != Connection.OFFLINE
    val sendNow = { if (held) asking = true else actions.sendNow(false) }
    MainScreen(WorkPlace.Main.OUTBOX, frame, actions, scroll) {
        RowsPage(scroll) {
            when {
                here == null -> item("page") { WhenHere(page, onRetry) {} }

                here.records.isEmpty() && here.unseen == 0 -> part("none") {
                    DsEmpty(
                        words(R.string.collect_outbox_none),
                        text = words(R.string.collect_outbox_none_text),
                        icon = DsIcons.Outbox,
                        action = words(R.string.collect_to_forms),
                        onAction = { actions.go(WorkPlace.Main.FORMS) }
                    )
                }

                else -> {
                    if (here.records.size > MANY) part("search") { RecordSearch(search, none = found.isEmpty()) }
                    val open = { record: RecordItem -> actions.go(WorkPlace.Record(record.id)) }
                    val more = { drawn += 100 }
                    attention(sorted.getValue(Stage.ATTENTION), frame.sending, now, drawn, more, open)
                    waiting(sorted.getValue(Stage.WAITING), frame, now, drawn, more, open, sendNow)
                    sent(sorted.getValue(Stage.SENT), drawn, more, open)
                    if (here.unseen > 0) {
                        part("unseen", above = DsTokens.space8) {
                            Quiet(words(R.string.collect_unseen, "n" to here.unseen))
                        }
                    }
                }
            }
        }
    }
    if (asking) SyncSheet(frame, actions.sendNow, onDismiss = { asking = false })
}

/** What waits stands in the order in which it is sent, the rest with the newest first. */
internal fun List<RecordItem>.at(stage: Stage): List<RecordItem> = filter { it.stage == stage }.let { found ->
    when (stage) {
        Stage.WAITING -> found.sortedBy { it.finishedAt }
        Stage.ATTENTION -> found.sortedByDescending { it.finishedAt }
        Stage.SENT -> found.sortedByDescending { it.sentAt }
    }
}

private fun LazyListScope.attention(
    records: List<RecordItem>,
    sending: Sending,
    now: Long,
    most: Int,
    onMore: () -> Unit,
    onOpen: (RecordItem) -> Unit
) {
    if (records.isEmpty()) return
    part("attention", above = DsTokens.space8) { DsHeading(words(R.string.collect_need_attention)) }
    cards(records, sending, now, most, onOpen)
    more("attention", records.size - most, onMore)
}

private fun LazyListScope.waiting(
    records: List<RecordItem>,
    frame: Frame,
    now: Long,
    most: Int,
    onMore: () -> Unit,
    onOpen: (RecordItem) -> Unit,
    onSendNow: () -> Unit
) {
    if (records.isEmpty()) return
    part("waiting", above = DsTokens.space8) {
        DsHeading(words(R.string.collect_waiting))
        Quiet(speaker().whyWaiting(frame.sending))
        DsButton(
            words(R.string.collect_send_now),
            onSendNow,
            icon = DsIcons.Send,
            busy = frame.sendNow.busy
        )
    }
    cards(records, frame.sending, now, most, onOpen)
    more("waiting", records.size - most, onMore)
}

private fun LazyListScope.sent(records: List<RecordItem>, most: Int, onMore: () -> Unit, onOpen: (RecordItem) -> Unit) {
    if (records.isEmpty()) return
    part("sent", below = DsTokens.space4, above = DsTokens.space8) {
        DsHeading(words(R.string.collect_sent))
        Quiet(words(R.string.collect_sent_text))
    }
    rows(records.take(most), { it.id }) { record ->
        val line = speaker().reviewLine(record.review)
        DsRow(record.title, supporting = record.moment(), onClick = { onOpen(record) }, end = {
            if (record.corrected) {
                DsStatus(RecordState.SENT, text = words(R.string.collect_corrected_short))
            } else {
                DsStatus(line.state, text = line.text)
            }
        })
    }
    more("sent", records.size - most, onMore)
}

private fun LazyListScope.more(of: String, left: Int, onMore: () -> Unit) {
    if (left <= 0) return
    part("more $of") {
        QuietButton(words(R.string.collect_records_more, "n" to left), onMore)
    }
}

private fun LazyListScope.cards(
    records: List<RecordItem>,
    sending: Sending,
    now: Long,
    most: Int,
    onOpen: (RecordItem) -> Unit
) {
    for (record in records.take(most)) {
        item(record.id, "card") {
            Column(
                Modifier.pageWidth().padding(horizontal = DsTokens.spacePage).padding(bottom = DsTokens.space12)
            ) { RecordCard(record, speaker().recordLine(record, sending, now)) { onOpen(record) } }
        }
    }
}

/** A record that has not arrived: what it is, how far it has come, and why it does not go on. */
@Composable
private fun RecordCard(record: RecordItem, line: RecordLine, onClick: () -> Unit) = DsCard(onClick = onClick) {
    Column {
        Text(record.title, style = DsType.titleS)
        Text(record.moment(), color = Ds.colours.muted, style = DsType.caption)
    }
    Column(verticalArrangement = Arrangement.spacedBy(DsTokens.space8)) {
        DsStatus(line.state, text = line.text)
        if (line.state == RecordState.SENDING) {
            DsProgressLine(line.share ?: 0f, Modifier.semantics { contentDescription = line.text })
        }
        if (line.note.isNotEmpty()) Text(line.note, color = Ds.colours.muted, style = DsType.caption)
    }
}

/** "Wells and water, finished 26 Dec, 10:42". Once it is sent the row says so itself, and the day is enough. */
@Composable
private fun RecordItem.moment(): String {
    val formats = formats()
    val name = form.orRecord()
    return if (stage == Stage.SENT) {
        "$name · ${formats.date(sentAt, DateStyle.DAY)}"
    } else {
        words(
            R.string.collect_record_finished,
            "form" to name,
            "when" to formats.dateTime(finishedAt, DateStyle.DAY)
        )
    }
}
