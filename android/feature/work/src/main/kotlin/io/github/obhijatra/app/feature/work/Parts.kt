// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.core.designsystem.ButtonKind
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsDivider
import io.github.obhijatra.app.core.designsystem.DsOption
import io.github.obhijatra.app.core.designsystem.DsScreen
import io.github.obhijatra.app.core.designsystem.DsSearchField
import io.github.obhijatra.app.core.designsystem.DsSheet
import io.github.obhijatra.app.core.designsystem.DsTopBar
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.Leave
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.collectLatest

/** Up to so many rows are seen at a glance; a longer list can be searched. */
internal const val MANY = 8

/** Where the lines between rows with a sign begin: under their words. */
internal val BESIDE_SIGN = DsTokens.spacePage + DsTokens.sizeIcon + DsTokens.space16

/** A page of which only what is in sight is drawn. Rows go from edge to edge; the rest goes into a [part]. */
@Composable
internal fun RowsPage(scroll: LazyListState, content: LazyListScope.() -> Unit) = LazyColumn(
    Modifier.fillMaxSize(),
    scroll,
    contentPadding = PaddingValues(vertical = DsTokens.space16),
    horizontalAlignment = Alignment.CenterHorizontally,
    content = content
)

/**
 * Goes to the top of the page when [news] appears there. A list keeps its place when something comes in above it, so
 * whoever pressed a button at the foot would not see the answer.
 */
@Composable
internal fun UpFor(news: Any?, scroll: LazyListState) = LaunchedEffect(news) {
    if (news != null) scroll.scrollToItem(0)
}

/** What stands between the rows, with the margins of a page and [below] as the room under it. */
internal fun LazyListScope.part(
    key: String,
    below: Dp = DsTokens.space16,
    above: Dp = 0.dp,
    content: @Composable ColumnScope.() -> Unit
) = item(key) {
    Column(
        Modifier.pageWidth().padding(horizontal = DsTokens.spacePage).padding(top = above, bottom = below),
        verticalArrangement = Arrangement.spacedBy(DsTokens.space8),
        content = content
    )
}

/**
 * One row for each of [items], with a line between them that begins at [indent]. No two of a page have the same [key].
 * It may be any word, also one that a [part] of the page has.
 */
internal fun <T> LazyListScope.rows(
    items: List<T>,
    key: (T) -> String,
    indent: Dp = DsTokens.spacePage,
    row: @Composable (T) -> Unit
) = itemsIndexed(items, { _, item -> "row ${key(item)}" }, { _, _ -> "row" }) { i, item ->
    Column(Modifier.pageWidth()) {
        row(item)
        if (i < items.lastIndex) DsDivider(Modifier.padding(start = indent, end = DsTokens.spacePage))
    }
}

/** Not wider than is good to read. */
internal fun Modifier.pageWidth(): Modifier = widthIn(max = DsTokens.sizeSheetMax).fillMaxWidth()

/** A screen below one of the four main ones: a heading, an arrow back, and [content] that moves under it. */
@Composable
internal fun SubScreen(
    title: String,
    onBack: () -> Unit,
    scroll: LazyListState,
    subtitle: String? = null,
    actions: (@Composable () -> Unit)? = null,
    content: @Composable () -> Unit
) = DsScreen(
    { DsTopBar(title, subtitle = subtitle, leave = Leave.BACK, onLeave = onBack) },
    scroll = scroll,
    actions = actions,
    snackbars = LocalSnackbars.current
) { content() }

/**
 * What was typed into a search field, for a search that is made elsewhere: [onSearch] hears of it a moment after the
 * last letter. Android must not keep it, because it may be a name; so whoever comes back to the screen finds there
 * what was looked for [before], if that is known.
 */
@Composable
internal fun rememberSearch(before: String?, onSearch: (String) -> Unit): TextFieldState {
    val search = remember { TextFieldState(before.orEmpty()) }
    val tell by rememberUpdatedState(onSearch)
    LaunchedEffect(search) {
        snapshotFlow { search.text.toString() }.collectLatest {
            if (it.isNotEmpty()) delay(200)
            tell(it)
        }
    }
    return search
}

/** Looks for records by their own name or that of their form. [none] of them is called that. */
@Composable
internal fun RecordSearch(search: TextFieldState, none: Boolean) {
    DsSearchField(search, words(R.string.collect_records_search))
    if (none) {
        Quiet(
            words(R.string.collect_records_none_found),
            Modifier.semantics { liveRegion = LiveRegionMode.Polite }
        )
    }
}

/** What a page says about itself before anything else. */
@Composable
internal fun Quiet(text: String, modifier: Modifier = Modifier) =
    Text(text, modifier, color = Ds.colours.muted, style = DsType.body)

/** For what few people need. Its words stand at the edge of the page, like the text above and below it. */
@Composable
internal fun QuietButton(text: String, onClick: () -> Unit) =
    DsButton(text, onClick, Modifier.offset(x = -DsTokens.space12), ButtonKind.QUIET)

/**
 * Facts about one thing, each under the word for it. They can be selected, to be copied or compared.
 *
 * @param spelt the name of a fact that people compare letter by letter: its script tells l, I and 1 apart.
 */
@Composable
internal fun Facts(facts: List<Pair<String, String>>, modifier: Modifier = Modifier, spelt: String? = null) =
    SelectionContainer(modifier) {
        Column(verticalArrangement = Arrangement.spacedBy(DsTokens.space12)) {
            for ((name, value) in facts) {
                Column(Modifier.fillMaxWidth().semantics(mergeDescendants = true) {}) {
                    Text(name, color = Ds.colours.muted, style = DsType.caption)
                    Text(value, fontFamily = FontFamily.Monospace.takeIf { name == spelt }, style = DsType.body)
                }
            }
        }
    }

/** One of a few things, chosen with one press. */
@Composable
internal fun <T> ChoiceSheet(
    title: Int,
    choices: List<T>,
    chosen: T,
    label: @Composable (T) -> CharSequence,
    onChoose: (T) -> Unit,
    onDone: () -> Unit
) = DsSheet(words(title), onDone) {
    Column(Modifier.selectableGroup(), Arrangement.spacedBy(DsTokens.space8)) {
        for (choice in choices) {
            DsOption(label(choice), choice == chosen, {
                onDone()
                if (choice != chosen) onChoose(choice)
            })
        }
    }
}

/** The beginning of a long text, up to the end of a word. Said in full on the screen that the text belongs to. */
internal fun shortened(text: String, most: Int = 140): String {
    val line = text.trim().replace(Regex("\\s+"), " ")
    if (line.length <= most) return line
    val end = line.lastIndexOf(' ', most).takeIf { it > most / 2 } ?: most
    return line.substring(0, end).trimEnd(',', ';', ':', '.', '।', ' ') + "…"
}
