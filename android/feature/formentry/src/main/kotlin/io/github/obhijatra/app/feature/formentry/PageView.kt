// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsRow
import io.github.obhijatra.app.core.designsystem.DsShapes
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.engine.api.FormNode
import io.github.obhijatra.app.engine.api.GroupNode
import io.github.obhijatra.app.engine.api.PageKind
import io.github.obhijatra.app.engine.api.QuestionType
import io.github.obhijatra.app.engine.api.Text as Wording

/** A page of the form: one question, several, or the entries of a repeat. */
@Composable
internal fun PageView(form: FillState, view: View) {
    val page = view.page ?: return
    val searches = form.searches
    val long = page.questions.filter(::hasOwnRows)
    long.forEach { key(it.id) { searches.Watch(it) } }
    val parts = remember(page, long.map(searches::listed)) { partsOf(page, searches::listed) }
    Arriving(form, view) { at ->
        when (at) {
            At.Top, At.Problems -> 0
            is At.Question -> ABOVE + parts.indexOfFirst { it.key == Part.keyOf(at.id) }
            is At.Fault -> ABOVE + parts.indexOfFirst { it.key == Part.keyOf(at.id) }
            is At.Entry -> ABOVE + parts.indexOfFirst { it.key == at.id?.let(Part::keyOf) ?: Part.addTo(at.repeat) }
        }
    }
    val isAlone = page.ref.kind == PageKind.QUESTION
    Lines(view) {
        item("above") { AbovePage(form, view, Modifier.pageWidth()) }
        items(parts, { it.key }, { it::class }) { part ->
            PartView(form, part, isAlone, view.focuses, Modifier.pageWidth().padding(top = gapAbove(part, isAlone)))
        }
    }
}

/** What stands on the screen, drawn only where it is seen. */
@Composable
internal fun Lines(view: View, content: LazyListScope.() -> Unit) = LazyColumn(
    Modifier.fillMaxSize(),
    view.list,
    PaddingValues(vertical = DsTokens.space16),
    horizontalAlignment = Alignment.CenterHorizontally,
    content = content
)

/** How many lines stand above the first part. */
private const val ABOVE = 1

internal fun Modifier.pageWidth(): Modifier =
    widthIn(max = DsTokens.sizeSheetMax).fillMaxWidth().padding(horizontal = DsTokens.spacePage)

private fun gapAbove(part: Part, isAlone: Boolean): Dp = when (part) {
    is Part.PageHeading, is Part.About -> DsTokens.space12
    is Part.Row, is Part.Search -> DsTokens.space8
    is Part.Card -> DsTokens.space12
    is Part.Add -> DsTokens.space16
    is Part.GroupHeading, is Part.EntryHeading -> DsTokens.space32
    is Part.Question, is Part.Note -> if (isAlone) DsTokens.space12 else DsTokens.space24
}

/** Where one is, and what the person has to know before reading on. */
@Composable
internal fun AbovePage(form: FillState, view: View, modifier: Modifier) {
    Column(modifier, verticalArrangement = Arrangement.spacedBy(DsTokens.space12)) {
        PositionLine(view.spot)
        form.correction?.let { RequestNote(it) }
        Troubles(form)
        if (view.screen.isFirst && form.definition.recordAudio != null) {
            DsNotice(words(R.string.fill_no_background_sound), tone = Tone.WARNING)
        }
        if (form.isRefused && form.isShared) WrongOnPage(form, view)
    }
}

/** "Section 2 of 3 · Household member 2 of 4 · Question 5" */
@Composable
private fun PositionLine(spot: Spot) {
    val context = LocalContext.current
    val position = buildList {
        spot.section?.let { n -> spot.sections?.let { add(words(R.string.fill_section_of, "n" to n, "of" to it)) } }
        spot.entries.forEach {
            val name = context.entryName(it.label)
            add(words(R.string.fill_entry_of, "label" to name, "n" to it.position, "of" to it.of))
        }
        spot.question?.let { add(words(R.string.fill_question_n, "n" to it)) }
    }
    if (position.isEmpty() && spot.around.isEmpty()) return
    Column {
        if (position.isNotEmpty()) {
            Text(position.joinToString(" · "), color = Ds.colours.muted, style = DsType.caption)
        }
        if (spot.around.isNotEmpty()) {
            val names = Wording.of(spot.around.joinToString(" › ") { it.plain })
            FormWords(names, style = DsType.caption, colour = Ds.colours.muted)
        }
    }
}

/** What the office wrote stays in sight on every page. */
@Composable
internal fun RequestNote(correction: Correction, modifier: Modifier = Modifier) = DsNotice(
    correction.note,
    modifier,
    Tone.WARNING,
    heading = correction.by?.let { words(R.string.fill_request_by, "name" to it) } ?: words(R.string.fill_request),
    icon = DsIcons.Flag
)

/** Several mistakes on one page, each with the way to it. */
@Composable
private fun WrongOnPage(form: FillState, view: View) {
    val context = LocalContext.current
    val focuses = view.focuses
    val wrong = view.page?.questions.orEmpty().mapNotNull { q -> form.answers.faultOf(q)?.let { q to it } }
    if (wrong.isEmpty()) return
    Column(
        Modifier
            .fillMaxWidth()
            .border(Ds.colours.border + 1.dp, Ds.colours.error, DsShapes.m)
            .padding(vertical = DsTokens.space12)
    ) {
        Text(
            words(R.string.common_fix_problems, "n" to wrong.size),
            Modifier
                .padding(horizontal = DsTokens.space16)
                .readable(focuses, focuses.problems)
                .semantics { heading() },
            color = Ds.colours.error,
            style = DsType.titleS
        )
        wrong.forEach { (question, fault) ->
            DsRow(
                nameOf(question),
                supporting = context.words(fault),
                onClick = { form.look(At.Fault(question.id)) }
            )
        }
    }
}

@Composable
private fun PartView(form: FillState, part: Part, isAlone: Boolean, focuses: Focuses, modifier: Modifier) {
    val searches = form.searches
    when (part) {
        is Part.Question ->
            QuestionBox(Asked(form, part.question, focuses, isAlone, isAlone || part.isLast), modifier)

        is Part.Note -> NoteBox(form, part.note, focuses, isAlone, modifier)

        is Part.PageHeading -> PageHeading(form, part.node, focuses, modifier)

        is Part.GroupHeading -> Column(modifier, Arrangement.spacedBy(DsTokens.space8)) {
            part.node.label?.let {
                val style = if (part.depth <= 1) DsType.title else DsType.titleS
                FormWords(it, Modifier.semantics { heading() }, style)
            }
            MediaBlock(form.gallery, part.node.media, part.node.label?.plain.orEmpty())
        }

        is Part.Search -> Column(modifier, Arrangement.spacedBy(DsTokens.space8)) {
            ChoiceSearch(searches.query(part.question.id), searches.hits(part.question))
            val asked = Asked(form, part.question, focuses, isAlone)
            if (part.question.type == QuestionType.SELECT_MULTIPLE || asked.chosen.isNotEmpty()) ChosenLine(asked)
            if (searches.listed(part.question).isEmpty()) NoMatch()
        }

        is Part.Row -> ChoiceRow(Asked(form, part.question, focuses, isAlone), part.choice, modifier)

        is Part.About -> AboutRepeat(form, part.repeat, !form.isShared, focuses, modifier)

        is Part.Card ->
            EntryCard(form, part.repeat, part.entry, modifier, Modifier.focusRequester(focuses.answer(part.entry.id)))

        is Part.EntryHeading -> EntryHeading(form, part.repeat, part.entry, focuses, modifier)

        is Part.Add -> AddEntry(form, part.repeat, modifier, Modifier.focusRequester(focuses.answer(part.repeat.id)))
    }
}

@Composable
private fun PageHeading(form: FillState, node: FormNode?, focuses: Focuses, modifier: Modifier) {
    val label = node?.label?.takeIf { it.said() != null }
    val readable = Modifier.readable(focuses, focuses.top).semantics { heading() }
    Column(modifier, Arrangement.spacedBy(DsTokens.space8)) {
        if (label != null) {
            FormWords(label, readable, DsType.title)
        } else {
            val name = words(R.string.fill_questions_together)
            Box(readable.size(1.dp).semantics { contentDescription = name })
        }
        if (node is GroupNode) MediaBlock(form.gallery, node.media, label?.plain.orEmpty())
    }
}
