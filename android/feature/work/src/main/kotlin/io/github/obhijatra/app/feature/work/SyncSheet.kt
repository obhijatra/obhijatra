// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.core.designsystem.ButtonKind
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsSheet
import io.github.obhijatra.app.core.designsystem.DsSwitch
import io.github.obhijatra.app.core.designsystem.DsTiles
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.Tile
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.strings.DateStyle
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.errorWords
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words

/** How sending goes, in full: what waits and why, how good the connection is, and "Send now". */
@Composable
internal fun SyncSheet(frame: Frame, actions: FrameActions, onDismiss: () -> Unit) {
    val sending = frame.sending
    val formats = formats()
    var mobile by remember { mutableStateOf(false) }
    DsSheet(
        words(R.string.collect_sync_title),
        onDismiss,
        actions = {
            if (sending.waiting > 0) {
                DsButton(
                    words(R.string.collect_send_now),
                    { actions.sendNow(mobile) },
                    kind = ButtonKind.FILLED,
                    icon = DsIcons.Send,
                    busy = frame.sendNow.busy
                )
            } else {
                // Nothing to send, but the office may have something new.
                DsButton(
                    words(R.string.android_sync_look),
                    { actions.sendNow(mobile && sending.formsHeld) },
                    icon = DsIcons.Sync,
                    busy = frame.sendNow.busy
                )
            }
        }
    ) {
        if (sending.unsent > 0) {
            val attention = Tile(
                formats.number(sending.attention),
                words(R.string.collect_need_attention),
                if (sending.attention > 0) Tone.ERROR else Tone.NEUTRAL
            )
            DsTiles(listOf(Tile(formats.number(sending.waiting), words(R.string.collect_waiting)), attention))
        }
        if (sending.networkClosed) {
            NetworkNotice(actions.networkOpened)
        } else {
            HowItGoes(frame.sendNow, sending)
        }
        Facts(
            listOf(
                words(R.string.collect_connection) to words(sending.connection.label),
                words(R.string.collect_last_exchange) to if (sending.lastSync == 0L) {
                    words(R.string.collect_never)
                } else {
                    formats.dateTime(sending.lastSync, DateStyle.SHORT)
                }
            )
        )
        if (sending.filesHeld || sending.formsHeld) {
            DsSwitch(
                words(if (sending.formsHeld) R.string.android_mobile_files else R.string.collect_send_mobile),
                mobile,
                { mobile = it },
                supporting = words(R.string.collect_send_mobile_hint),
                margin = 0.dp
            )
        }
    }
}

/** What came of pressing "Send now". Before that, and when it has no news, what waits and why. */
@Composable
private fun HowItGoes(last: SendNow, sending: Sending) {
    val over = last.finished && !last.busy
    val isAllDone = sending.unsent == 0 && !sending.formsComing
    val isOffline = sending.connection == Connection.OFFLINE
    when {
        over && last.error != null -> DsNotice(errorWords(last.error), tone = Tone.WARNING)

        over && isAllDone -> DsNotice(words(R.string.collect_sync_done), tone = Tone.SUCCESS)

        sending.waiting > 0 -> Text(speaker().whyWaiting(sending), style = DsType.body)

        // A record that waits for the person does not go by itself.
        sending.attention > 0 ->
            Text(words(R.string.collect_line_attention, "n" to sending.attention), style = DsType.body)

        isAllDone -> Text(words(R.string.collect_sync_nothing), style = DsType.body)

        // Then what forms need is not being fetched either.
        isOffline -> Text(words(R.string.collect_line_offline), style = DsType.body)
    }
    when {
        sending.formsHeld -> Text(words(R.string.android_forms_wifi_text), style = DsType.body)

        sending.formsComing && !isOffline ->
            Text(words(R.string.collect_line_forms_coming), style = DsType.body)
    }
}

private val Connection.label: Int
    get() = when (this) {
        Connection.CHECKING -> R.string.collect_connection_checking
        Connection.OFFLINE -> R.string.collect_connection_offline
        Connection.WEAK -> R.string.collect_connection_weak
        Connection.FAIR -> R.string.collect_connection_fair
        Connection.GOOD -> R.string.collect_connection_good
    }
