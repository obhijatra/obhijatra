// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import io.github.obhijatra.app.core.designsystem.DsEmpty
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsRow
import io.github.obhijatra.app.core.designsystem.DsStatus
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words

/** What the office wrote. @property unread nobody has opened it on this phone. */
@Immutable
data class MessageItem(
    val id: String,
    val title: String,
    val from: String,
    val at: Long,
    val unread: Boolean = false,
    val body: String = ""
)

class PageActions(val go: (WorkPlace) -> Unit = {}, val back: () -> Unit = {}, val retry: () -> Unit = {})

/** @param messages the newest first. */
@Composable
fun MessagesScreen(messages: Loaded<List<MessageItem>>, actions: PageActions) {
    val scroll = rememberLazyListState()
    val now = rememberNow()
    SubScreen(words(R.string.collect_messages), actions.back, scroll) {
        RowsPage(scroll) {
            val all = messages.orNull()
            stale(messages, actions.retry)
            if (!all.isNullOrEmpty()) part("intro") { Quiet(words(R.string.collect_messages_intro)) }
            when {
                all == null -> item("page") { WhenHere(messages, actions.retry) {} }

                all.isEmpty() -> part("none") {
                    DsEmpty(
                        words(R.string.collect_messages_none),
                        text = words(R.string.collect_messages_none_text),
                        icon = DsIcons.Mail
                    )
                }

                else -> rows(all, { it.id }, BESIDE_SIGN) { message ->
                    DsRow(
                        message.title,
                        supporting = words(
                            R.string.collect_message_from,
                            "name" to message.from,
                            "when" to formats().ago(message.at, maxOf(now, message.at))
                        ),
                        icon = if (message.unread) DsIcons.MarkEmailUnread else DsIcons.Mail,
                        onClick = { actions.go(WorkPlace.Message(message.id)) },
                        end = if (message.unread) ({ NewSign() }) else null
                    )
                }
            }
        }
    }
}

@Composable
private fun NewSign() = DsStatus(words(R.string.collect_new), tone = Tone.INFO, filled = true)

/** One message. Whoever makes its state marks it as read. */
@Composable
fun MessageScreen(message: Loaded<MessageItem>, actions: PageActions) {
    val scroll = rememberLazyListState()
    val here = message.orNull()
    SubScreen(here?.title ?: words(R.string.collect_message), actions.back, scroll) {
        RowsPage(scroll) {
            if (here == null) {
                item("page") { WhenHere(message, actions.retry) {} }
                return@RowsPage
            }
            stale(message, actions.retry)
            part("from") {
                Quiet(
                    words(
                        R.string.collect_message_from,
                        "name" to here.from,
                        "when" to formats().dateTime(here.at)
                    )
                )
            }
            part("body") { SelectionContainer { Text(here.body, style = DsType.bodyL) } }
        }
    }
}
