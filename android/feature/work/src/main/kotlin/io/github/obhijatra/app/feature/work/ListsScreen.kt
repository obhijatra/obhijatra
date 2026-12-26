// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import io.github.obhijatra.app.core.designsystem.DsEmpty
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsRow
import io.github.obhijatra.app.core.designsystem.DsSearchField
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.drop

/** A list that forms use, such as the households of an area. */
@Immutable
data class SharedList(val id: String, val title: String, val size: Int)

/** One entry of a list. @property id its ID in forms and records. */
@Immutable
data class EntryItem(val id: String, val label: String)

/**
 * The entries of one list that were [found]: a list can have 50,000 of them, so they are looked for rather than
 * scrolled through.
 *
 * @property more there are more than those in [found].
 */
@Immutable
data class ListPage(
    val id: String,
    val title: String,
    val size: Int,
    val found: List<EntryItem>,
    val more: Boolean = false
)

/**
 * @property search is called with what was typed, a moment after the last letter. The first 50 entries are enough.
 * @property more asks for more entries than were found the last time.
 */
class ListActions(
    val go: (WorkPlace) -> Unit = {},
    val back: () -> Unit = {},
    val search: (String) -> Unit = {},
    val more: () -> Unit = {},
    val retry: () -> Unit = {}
)

/**
 * @property facts the columns of the list with this entry's values.
 * @property changedHere a record on this phone has changed it, and the server does not know yet.
 */
@Immutable
data class EntryPage(val label: String, val facts: List<Pair<String, String>>, val changedHere: Boolean = false)

@Composable
fun ListsScreen(lists: Loaded<List<SharedList>>, actions: PageActions) {
    val scroll = rememberLazyListState()
    SubScreen(words(R.string.collect_lists), actions.back, scroll) {
        RowsPage(scroll) {
            val all = lists.orNull()
            if (!all.isNullOrEmpty()) part("intro") { Quiet(words(R.string.collect_lists_intro)) }
            when {
                all == null -> item("page") { WhenHere(lists, actions.retry) {} }

                all.isEmpty() -> part("none") {
                    DsEmpty(
                        words(R.string.collect_lists_none),
                        text = words(R.string.collect_lists_none_text),
                        icon = DsIcons.Table
                    )
                }

                else -> rows(all, { it.id }, BESIDE_SIGN) { list ->
                    DsRow(
                        list.title,
                        supporting = words(R.string.collect_list_size, "n" to list.size),
                        icon = DsIcons.Table,
                        onClick = { actions.go(WorkPlace.SharedList(list.id)) }
                    )
                }
            }
        }
    }
}

@Composable
fun ListScreen(page: Loaded<ListPage>, actions: ListActions) {
    val scroll = rememberLazyListState()
    val search = remember { TextFieldState() }
    val onSearch by rememberUpdatedState(actions.search)
    LaunchedEffect(search) {
        snapshotFlow { search.text.toString() }.drop(1).collectLatest {
            delay(200)
            onSearch(it)
        }
    }
    val list = page.orNull()
    SubScreen(list?.title ?: words(R.string.collect_list), actions.back, scroll) {
        RowsPage(scroll) {
            if (list == null) {
                item("page") { WhenHere(page, actions.retry) {} }
                return@RowsPage
            }
            part("search", below = DsTokens.space8) {
                DsSearchField(search, words(R.string.collect_list_search))
                Quiet(howMany(list), Modifier.semantics { liveRegion = LiveRegionMode.Polite })
            }
            rows(list.found, { it.id }) { entry ->
                DsRow(entry.label, onClick = { actions.go(WorkPlace.Entry(list.id, entry.id)) })
            }
            if (list.more) {
                part("more", above = DsTokens.space8) {
                    QuietButton(words(R.string.collect_list_more), actions.more)
                }
            }
        }
    }
}

@Composable
private fun howMany(list: ListPage): String = if (list.more) {
    words(R.string.collect_list_first, "n" to list.found.size, "all" to list.size)
} else {
    words(R.string.collect_list_found, "n" to list.found.size)
}

@Composable
fun EntryScreen(entry: Loaded<EntryPage>, actions: PageActions) {
    val scroll = rememberLazyListState()
    val here = entry.orNull()
    SubScreen(here?.label ?: words(R.string.collect_entry), actions.back, scroll) {
        RowsPage(scroll) {
            if (here == null) {
                item("page") { WhenHere(entry, actions.retry) {} }
                return@RowsPage
            }
            if (here.changedHere) part("changed") { DsNotice(words(R.string.collect_entry_changed_here)) }
            part("facts") { Facts(here.facts.map { (name, value) -> name to value.ifEmpty { "–" } }) }
        }
    }
}
