// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.annotation.StringRes
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.core.designsystem.ButtonKind
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsCard
import io.github.obhijatra.app.core.designsystem.DsDivider
import io.github.obhijatra.app.core.designsystem.DsError
import io.github.obhijatra.app.core.designsystem.DsIcon
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsRow
import io.github.obhijatra.app.core.designsystem.DsShapes
import io.github.obhijatra.app.core.designsystem.DsTiles
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.Tile
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words

/** The words at the end of the form, which differ when a record is being corrected. */
internal enum class Endings(
    @param:StringRes val finish: Int,
    @param:StringRes val about: Int,
    @param:StringRes val done: Int,
    @param:StringRes val after: Int
) {
    COLLECT(
        R.string.fill_finalise,
        R.string.fill_about_finalise,
        R.string.fill_done_collect,
        R.string.fill_after_collect
    ),
    CORRECTION(
        R.string.fill_save_correction,
        R.string.fill_about_correction,
        R.string.fill_done_correction,
        R.string.fill_after_correction
    );

    companion object {
        fun of(state: FillState) = if (state.correction == null) COLLECT else CORRECTION
    }
}

/** So many mistakes stand on the page at first, so that what comes after them can still be reached. */
private const val FIRST = 30
private const val MORE = 100

/** After the last question: how much was answered, what is still wrong, and what the buttons do. */
@Composable
internal fun EndPage(state: FillState, view: View) {
    val review = state.review ?: return
    var drawn by rememberSaveable { mutableIntStateOf(FIRST) }
    Arriving(state, view) { at -> if (at == At.Problems && review.problems.isNotEmpty()) 1 else 0 }
    Lines(view) {
        item("top") {
            EndLine {
                Troubles(state)
                state.correction?.let { RequestNote(it) }
                EndHeading(words(R.string.fill_end), view.focuses)
                if (review.hasQuestions) Text(words(R.string.fill_end_check), style = DsType.body)
                Counts(review)
            }
        }
        if (review.problems.isNotEmpty()) {
            item("problems") {
                EndLine {
                    Text(
                        words(R.string.common_fix_problems, "n" to review.problems.size),
                        Modifier.readable(view.focuses, view.focuses.problems).semantics { heading() },
                        color = Ds.colours.error,
                        style = DsType.titleS
                    )
                }
            }
        }
        items(review.problems.take(drawn), { it.question.value }) { problem ->
            ProblemCard(problem, Modifier.pageWidth().padding(top = DsTokens.space8)) {
                state.goTo(problem.question, At.Fault(problem.question))
            }
        }
        if (drawn < review.problems.size) {
            item("more") {
                DsButton(words(R.string.common_show_more), { drawn += MORE }, kind = ButtonKind.QUIET)
            }
        }
        item("after") {
            EndLine {
                Verdict(review)
                skippedWords(review)?.let { Text(it, color = Ds.colours.muted, style = DsType.body) }
                WhatHappens(state)
            }
        }
    }
}

/** That all is well, or that the form itself is wrong, about which the person can do nothing. */
@Composable
private fun Verdict(review: Review) {
    if (review.failed.isNotEmpty()) {
        DsNotice(
            words(R.string.fill_rules_failed_text, "names" to formats().list(review.failed)),
            tone = Tone.WARNING,
            heading = words(R.string.fill_rules_failed)
        )
    } else if (review.problems.isEmpty()) {
        DsNotice(
            words(R.string.fill_no_problems_text),
            tone = Tone.SUCCESS,
            heading = words(R.string.fill_no_problems)
        )
    }
}

@Composable
private fun EndLine(content: @Composable ColumnScope.() -> Unit) = Column(
    Modifier.pageWidth().padding(bottom = DsTokens.space16),
    Arrangement.spacedBy(DsTokens.space16),
    content = content
)

@Composable
internal fun EndHeading(text: String, focuses: Focuses) =
    Text(text, Modifier.readable(focuses, focuses.top).semantics { heading() }, style = DsType.headlineS)

@Composable
private fun Counts(review: Review) {
    val formats = formats()
    val problems = review.problems.size
    DsTiles(
        listOf(
            Tile(formats.number(review.answered), words(R.string.fill_count_answered)),
            Tile(formats.number(review.skipped), words(R.string.fill_count_skipped)),
            Tile(
                formats.number(problems),
                words(R.string.fill_count_problems),
                if (problems > 0) Tone.ERROR else Tone.NEUTRAL
            )
        )
    )
}

/** One mistake: where it is, the question, and what is wrong. Pressing it leads there. */
@Composable
private fun ProblemCard(problem: Listed, modifier: Modifier, onOpen: () -> Unit) {
    val context = LocalContext.current
    DsCard(modifier, onClick = onOpen) {
        Column(verticalArrangement = Arrangement.spacedBy(DsTokens.space4)) {
            if (problem.entries.isNotEmpty()) {
                Text(
                    problem.entries.joinToString(" · ", transform = context::titleOf),
                    color = Ds.colours.muted,
                    style = DsType.caption
                )
            }
            Text(problem.label.said() ?: problem.field, style = DsType.label)
            DsError(context.words(problem.fault))
        }
    }
}

@Composable
private fun skippedWords(review: Review): String? = when {
    review.skipped == 0 -> null
    review.leftBlank == 0 -> words(R.string.fill_skipped_all)
    review.notRelevant == 0 -> words(R.string.fill_blank_all, "n" to review.leftBlank)
    else -> words(R.string.fill_skipped_some, "n" to review.leftBlank)
}

@Composable
private fun WhatHappens(state: FillState) = Column(
    Modifier.fillMaxWidth().border(Ds.colours.border, Ds.colours.hairline, DsShapes.l)
) {
    val endings = Endings.of(state)
    if (state.correction == null) {
        DsRow(words(R.string.fill_save_draft), supporting = words(R.string.fill_about_draft), icon = DsIcons.EditNote)
        DsDivider()
    }
    DsRow(words(endings.finish), supporting = words(endings.about), icon = DsIcons.Lock)
}

/** The form is locked and stored. */
@Composable
internal fun FinishedPage(state: FillState, view: View, after: AfterFinishing?) {
    if (state.finished == null) return
    Arriving(state, view) { 0 }
    Lines(view) {
        item {
            EndLine {
                val endings = Endings.of(state)
                DsIcon(DsIcons.CheckCircle, size = 48.dp, colour = Ds.colours.success)
                EndHeading(after?.heading ?: words(endings.done), view.focuses)
                state.recordName?.let { Text(it, style = DsType.titleS) }
                Text(after?.text ?: words(endings.after), color = Ds.colours.muted, style = DsType.body)
            }
        }
    }
}
