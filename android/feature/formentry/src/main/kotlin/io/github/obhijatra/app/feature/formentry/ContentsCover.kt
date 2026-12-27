// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.activity.compose.BackHandler
import androidx.annotation.StringRes
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.retain.retain
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.core.designsystem.ButtonKind
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsActionArea
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsIcon
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsLoading
import io.github.obhijatra.app.core.designsystem.DsScreen
import io.github.obhijatra.app.core.designsystem.DsSearchField
import io.github.obhijatra.app.core.designsystem.DsShapes
import io.github.obhijatra.app.core.designsystem.DsTopBar
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.Leave
import io.github.obhijatra.app.core.designsystem.focusRing
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.engine.api.NodeKind
import io.github.obhijatra.app.engine.api.OutlineItem
import io.github.obhijatra.app.engine.api.PageKind
import io.github.obhijatra.app.engine.api.QuestionStatus
import io.github.obhijatra.app.engine.api.Text as Wording
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.withContext

/** What covers the form, whole, with the way back to it. */
@Composable
internal fun CoverOver(state: FillState, cover: Cover) {
    if (cover is Cover.Contents) return ContentsCover(state)
    val question = (cover as Cover.OfQuestion).let { state.questionNow(it.question) }
    if (question == null) {
        // The question does not apply any more, so there is nothing to answer.
        SideEffect { state.uncover() }
        return
    }
    val asked = Asked(state, question, state.view.focuses, !state.isShared)
    when (cover) {
        is Cover.Choices -> ChoicesCover(asked, state::uncover)
        is Cover.Camera -> CameraCover(asked, state::uncover)
        is Cover.Scanner -> ScannerCover(asked, state::uncover)
        is Cover.Sketch -> SketchCover(asked, cover.sheet, state::uncover)
    }
}

/** Every question of the form with how it stands, to go to one. */
@Composable
private fun ContentsCover(state: FillState) {
    BackHandler(onBack = state::uncover)
    val outline by produceState<List<OutlineItem>?>(null) { value = state.outline() }
    val list = rememberLazyListState()
    DsScreen(
        { DsTopBar(words(R.string.fill_contents), leave = Leave.CLOSE, onLeave = state::uncover) },
        scroll = list,
        actions = {
            DsActionArea {
                DsButton(words(R.string.fill_to_end), state::goToEnd, kind = ButtonKind.TONAL, icon = DsIcons.Flag)
            }
        }
    ) {
        when (val items = outline) {
            null -> DsLoading(words(R.string.common_loading), Modifier.fillMaxSize())
            else -> Contents(state, items, list)
        }
    }
}

@Composable
private fun Contents(state: FillState, outline: List<OutlineItem>, list: LazyListState) {
    // Not rememberTextFieldState, which would hand it to Android: people look for what they have entered.
    val query = retain { TextFieldState() }
    val found by produceState(outline, outline) {
        val texts by lazy { outline.associateWith { forSearch(it.label.said() ?: it.path) } }
        snapshotFlow { query.text.toString() }.collectLatest { text ->
            value = if (text.isBlank()) {
                outline
            } else {
                delay(SEARCH_WAIT)
                withContext(Dispatchers.Default) { found(outline, text) { texts.getValue(it) } }
            }
        }
    }
    val here = remember(outline) { outline.indexOfFirst { isHere(state, it) } }
    // A little of what comes before shows that the list goes on upwards.
    LaunchedEffect(Unit) { if (here > BEFORE) list.scrollToItem(here - BEFORE) }
    Column(Modifier.fillMaxSize(), horizontalAlignment = Alignment.CenterHorizontally) {
        // Above the list, which begins in the middle of a long form: nobody would look for it far up.
        if (outline.size > MANY) {
            DsSearchField(
                query,
                words(R.string.fill_contents_search),
                Modifier.pageWidth().padding(vertical = DsTokens.space8)
            )
        }
        LazyColumn(
            Modifier.fillMaxWidth().weight(1f),
            list,
            PaddingValues(vertical = DsTokens.space8),
            horizontalAlignment = Alignment.CenterHorizontally
        ) {
            if (found.isEmpty()) {
                item("none") { Text(words(R.string.common_no_match), Modifier.pageWidth(), style = DsType.body) }
            }
            items(found, { it.id.value }) { item ->
                ContentsRow(state, item, isHere(state, item)) { state.goTo(item.id, At.Question(item.id)) }
            }
        }
    }
}

private const val SEARCH_WAIT = 150L
private const val BEFORE = 2
private const val DEEPEST = 4

/** A group on the page of its first question is not where one is; the question is. */
private fun isHere(state: FillState, item: OutlineItem): Boolean {
    val page = state.view.page ?: return false
    return item.id == (if (page.ref.kind == PageKind.QUESTION) page.nodes.firstOrNull() else page.node)?.id
}

private enum class Standing(@param:StringRes val words: Int, val icon: DsIcon?) {
    ANSWERED(R.string.fill_state_answered, DsIcons.CheckCircle),
    EMPTY(R.string.fill_state_empty, null),
    MISSING(R.string.fill_state_missing, DsIcons.Warning),
    PROBLEM(R.string.fill_state_problem, DsIcons.Error);

    companion object {
        fun of(state: FillState, item: OutlineItem): Standing? = when {
            item.kind != NodeKind.QUESTION -> null
            state.answers.unread(item.id) != null -> PROBLEM
            item.status == QuestionStatus.ANSWERED -> ANSWERED
            item.status == QuestionStatus.MISSING -> MISSING
            item.status == QuestionStatus.PROBLEM -> PROBLEM
            else -> EMPTY
        }
    }
}

@Composable
private fun ContentsRow(state: FillState, item: OutlineItem, isHere: Boolean, onOpen: () -> Unit) {
    val standing = Standing.of(state, item)
    val ground = if (isHere) Modifier.background(Ds.colours.selected, DsShapes.s) else Modifier
    Row(
        Modifier
            .widthIn(max = DsTokens.sizeSheetMax)
            .fillMaxWidth()
            .padding(horizontal = DsTokens.space8)
            .then(ground)
            .focusRing(DsShapes.s, inside = true)
            .clip(DsShapes.s)
            .clickable(role = Role.Button, onClick = onOpen)
            .heightIn(min = DsTokens.sizeTargetMin)
            .padding(horizontal = DsTokens.space8, vertical = DsTokens.space8)
            .padding(start = DsTokens.space16 * item.depth.coerceAtMost(DEEPEST)),
        Arrangement.spacedBy(DsTokens.space12),
        Alignment.CenterVertically
    ) {
        Column(Modifier.weight(1f)) {
            val label = item.label ?: Wording.of(item.path.substringAfterLast('/'))
            FormWords(label, style = if (standing == null) DsType.titleS else DsType.body)
            standing?.let { StandingLine(it) }
            if (isHere) Text(words(R.string.fill_here), style = DsType.caption.copy(fontWeight = DsTokens.weightStrong))
        }
    }
}

@Composable
private fun StandingLine(standing: Standing) {
    val colour = when (standing) {
        Standing.ANSWERED -> Ds.colours.success
        Standing.EMPTY -> Ds.colours.muted
        Standing.MISSING -> Ds.colours.warning
        Standing.PROBLEM -> Ds.colours.error
    }
    Row(horizontalArrangement = Arrangement.spacedBy(DsTokens.space4), verticalAlignment = Alignment.CenterVertically) {
        standing.icon?.let { DsIcon(it, size = 16.dp, colour = colour) }
        Text(words(standing.words), color = colour, style = DsType.caption)
    }
}
