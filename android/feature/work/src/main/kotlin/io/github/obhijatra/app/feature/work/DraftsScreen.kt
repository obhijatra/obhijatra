// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import android.content.Context
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.material3.LocalContentColor
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.core.designsystem.ButtonKind
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsDialog
import io.github.obhijatra.app.core.designsystem.DsEmpty
import io.github.obhijatra.app.core.designsystem.DsIconButton
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsRow
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.errorWords
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words
import java.text.Collator

/**
 * @property title null when it cannot be read any more.
 * @property correction it corrects a record that was finished before.
 */
@Immutable
data class DraftItem(
    val id: String,
    val title: String?,
    val form: FormName?,
    val changedAt: Long,
    val correction: Boolean = false
)

/** "Wells and water, changed 3 minutes ago", and what to do about one that cannot be read any more. */
@Composable
internal fun DraftItem.line(now: Long): String {
    val values = arrayOf<Pair<String, Any>>(
        "form" to form.orRecord(),
        "when" to formats().ago(changedAt, maxOf(now, changedAt))
    )
    val about = words(if (correction) R.string.collect_correction_from else R.string.collect_draft_from, *values)
    return if (title == null) words(R.string.collect_damaged_draft, "about" to about) else about
}

/** @property problem the code of what went wrong when a draft was to be deleted, or null. */
@Immutable
data class DraftsState(val drafts: Loaded<List<DraftItem>> = Loaded.Soon, val problem: String? = null)

/** @property delete is called once the person has confirmed it. */
class DraftsActions(val delete: (draft: String) -> Unit = {}, val retry: () -> Unit = {})

private enum class Order(val label: Int) {
    CHANGED(R.string.collect_order_changed),
    NAME(R.string.collect_order_name)
}

/** What was begun and not finished. */
@Composable
fun DraftsScreen(state: DraftsState, frame: Frame, frameActions: FrameActions, actions: DraftsActions) {
    val scroll = rememberLazyListState()
    val now = rememberNow()
    var asked by remember { mutableStateOf<DraftItem?>(null) }
    val search = remember { TextFieldState() }
    var order by rememberSaveable { mutableStateOf(Order.CHANGED) }
    var ordering by rememberSaveable { mutableStateOf(false) }
    val drafts = state.drafts.orNull()
    val typed = search.text.toString()
    val speaker = speaker()
    val shown = remember(drafts, typed, order, speaker) {
        val found = drafts.orEmpty().filter { speaker.matches(speaker.titleOf(it.title), it.form, typed) }
        if (order == Order.NAME) found.sortedWith(speaker.byName()) else found.sortedByDescending { it.changedAt }
    }
    UpFor(state.problem, scroll)
    MainScreen(WorkPlace.Main.DRAFTS, frame, frameActions, scroll) {
        RowsPage(scroll) {
            stale(state.drafts, actions.retry)
            if (state.problem != null) {
                part("problem") { DsNotice(errorWords(state.problem, triesAgain = false), tone = Tone.ERROR) }
            }
            when {
                drafts == null -> item("drafts") { WhenHere(state.drafts, actions.retry) {} }

                drafts.isEmpty() -> part("none") {
                    DsEmpty(
                        words(R.string.collect_drafts_none),
                        text = words(R.string.collect_drafts_none_text),
                        icon = DsIcons.EditNote,
                        action = words(R.string.collect_to_forms),
                        onAction = { frameActions.go(WorkPlace.Main.FORMS) }
                    )
                }

                else -> {
                    part("intro", below = DsTokens.space8) { Quiet(words(R.string.collect_drafts_intro)) }
                    if (drafts.size > MANY) {
                        part("search", below = 0.dp, above = DsTokens.space8) {
                            RecordSearch(search, none = shown.isEmpty())
                            if (shown.size > 1) OrderButton(order) { ordering = true }
                        }
                    }
                    rows(shown, { it.id }) { draft ->
                        val title = speaker.titleOf(draft.title)
                        DsRow(
                            title,
                            supporting = draft.line(now),
                            onClick = { frameActions.go(WorkPlace.Draft(draft.id)) },
                            end = { DeleteButton(title) { asked = draft } }
                        )
                    }
                }
            }
        }
    }
    if (ordering) {
        ChoiceSheet(R.string.collect_order, Order.entries, order, { words(it.label) }, { order = it }) {
            ordering = false
        }
    }
    asked?.let { draft ->
        DsDialog(
            words(R.string.collect_draft_delete_ask, "title" to speaker.titleOf(draft.title)),
            words(R.string.collect_draft_delete),
            onConfirm = {
                asked = null
                actions.delete(draft.id)
            },
            onDismiss = { asked = null },
            text = words(R.string.collect_draft_delete_text),
            dangerous = true
        )
    }
}

private fun Context.byName(): Comparator<DraftItem> {
    val letters = Collator.getInstance(resources.configuration.locales[0])
    return Comparator { a, b -> letters.compare(titleOf(a.title), titleOf(b.title)) }
}

@Composable
private fun OrderButton(order: Order, onClick: () -> Unit) {
    val what = words(R.string.collect_order)
    DsButton(
        words(order.label),
        onClick,
        Modifier.offset(x = -DsTokens.space12).semantics { onClick(what, null) },
        ButtonKind.QUIET,
        DsIcons.Sort
    )
}

/** Quieter than the names beside it: nobody comes here to delete. */
@Composable
private fun DeleteButton(title: String, onClick: () -> Unit) =
    CompositionLocalProvider(LocalContentColor provides Ds.colours.muted) {
        DsIconButton(DsIcons.Delete, words(R.string.collect_draft_delete_what, "title" to title), onClick)
    }

/** What to say in a snackbar when a draft is gone. */
fun Context.draftDeleted(): String = words(R.string.collect_draft_deleted)
