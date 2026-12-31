// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.intl.LocaleList
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsRow
import io.github.obhijatra.app.core.designsystem.DsSwitch
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.engine.api.EntryNode
import io.github.obhijatra.app.engine.api.Heading
import io.github.obhijatra.app.engine.api.Text as Wording

/**
 * The answers of a finished record, to read; every question that applied, with a heading for each group and entry.
 * It scrolls by itself and belongs into a screen with a bar at the top.
 *
 * @param above what the reader should know first, such as how the record stands and what the office wrote.
 */
@Composable
fun RecordView(
    reader: RecordReader,
    modifier: Modifier = Modifier,
    list: LazyListState = rememberLazyListState(),
    above: (@Composable () -> Unit)? = null
) {
    val spoken = languageTagOf(reader.definition.languages, reader.language)
    val lines = reader.lines
    CompositionLocalProvider(LocalFormLanguage provides spoken?.let { LocaleList(it) }) {
        LazyColumn(
            modifier.fillMaxSize(),
            list,
            PaddingValues(vertical = DsTokens.space16),
            horizontalAlignment = Alignment.CenterHorizontally
        ) {
            if (above != null) item("above") { Box(Modifier.pageWidth()) { above() } }
            item("tools") { Tools(reader) }
            if (lines.isEmpty()) {
                item("nothing") {
                    Text(
                        words(R.string.common_nothing_here),
                        Modifier.pageWidth(),
                        color = Ds.colours.muted,
                        style = DsType.body
                    )
                }
            }
            items(lines, { it.key }, { it::class }) { line ->
                when (line) {
                    is ReadLine.Heading -> LineHeading(line)

                    is ReadLine.Answered -> LineOf(line.question.label) { AnswerView(reader.gallery, line.question) }

                    is ReadLine.Shown -> LineOf(line.note.label) {
                        Text(
                            LocalContext.current.workedOut(line.note.value.orEmpty()),
                            style = DsType.bodyL.copy(fontWeight = DsTokens.weightStrong)
                        )
                    }
                }
            }
        }
    }
}

@Composable
private fun Tools(reader: RecordReader) {
    val languages = reader.definition.languages.filter { it.name.isNotEmpty() }
    var isChoosing by rememberSaveable { mutableStateOf(false) }
    Column(Modifier.widthIn(max = DsTokens.sizeSheetMax)) {
        DsSwitch(words(R.string.fill_show_unanswered), reader.showsAll, reader::showAll)
        if (languages.size > 1) {
            DsRow(
                words(R.string.fill_form_language),
                supporting = languageName(reader.language),
                icon = DsIcons.Translate,
                onClick = { isChoosing = true }
            )
        }
    }
    if (isChoosing) LanguageSheet(languages, reader.language, { isChoosing = false }, reader::speak)
}

@Composable
private fun LineHeading(line: ReadLine.Heading) {
    val entry = line.node as? EntryNode
    val style = if (line.depth == 0) DsType.title else DsType.titleS
    val modifier = Modifier.pageWidth().padding(top = DsTokens.space24).semantics { heading() }
    if (entry != null) {
        Text(LocalContext.current.entryTitle(entry, line.label), modifier, style = style)
    } else {
        line.label?.let { FormWords(it, modifier, style) }
    }
}

@Composable
private fun LineOf(label: Wording?, answer: @Composable () -> Unit) = Column(
    // Read out together: the question, then its answer.
    Modifier.pageWidth().padding(top = DsTokens.space16).semantics(mergeDescendants = true) {},
    Arrangement.spacedBy(DsTokens.space4)
) {
    val muted = Ds.colours.muted
    val named = label?.takeIf { it.said() != null }
    if (named == null) {
        Text(words(R.string.fill_no_label), color = muted, style = DsType.body)
    } else {
        FormWords(named, colour = muted)
    }
    answer()
}
