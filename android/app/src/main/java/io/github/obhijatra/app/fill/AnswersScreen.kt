// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.fill

import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsScreen
import io.github.obhijatra.app.core.designsystem.DsTopBar
import io.github.obhijatra.app.core.designsystem.Leave
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.feature.formentry.FormNotOpen
import io.github.obhijatra.app.feature.formentry.FormOpening
import io.github.obhijatra.app.feature.formentry.RecordView
import io.github.obhijatra.app.feature.formentry.WayOn
import io.github.obhijatra.app.feature.work.shown

/** The answers of a finished record, to be read. */
@Composable
fun AnswersScreen(holder: AnswersHolder, modifier: Modifier = Modifier) {
    val stage by holder.stage.collectAsStateWithLifecycle()
    when (val now = stage) {
        AnswersStage.Opening -> FormOpening(words(R.string.collect_answers), holder::back, modifier)

        is AnswersStage.Refused -> FormNotOpen(
            words(R.string.collect_answers),
            words(R.string.common_load_failed),
            now.why.inWords(),
            listOf(
                WayOn(words(R.string.common_back), onTake = holder::back),
                WayOn(words(R.string.common_try_again), onTake = holder::retry)
            ),
            holder::back,
            modifier,
            details = now.why.forSupport()
        )

        is AnswersStage.Open -> OpenAnswers(holder, now, modifier)
    }
}

@Composable
private fun OpenAnswers(holder: AnswersHolder, open: AnswersStage.Open, modifier: Modifier) {
    DisposableEffect(holder) {
        holder.answersOnScreen(true)
        onDispose { holder.answersOnScreen(false) }
    }
    val list = rememberLazyListState()
    DsScreen(
        { DsTopBar(open.title, subtitle = open.form.shown(), leave = Leave.BACK, onLeave = holder::back) },
        modifier,
        scroll = list
    ) {
        RecordView(open.reader, list = list, above = noteOf(open))
    }
}

/** What the office wrote stands above the answers that it is about. */
private fun noteOf(open: AnswersStage.Open): (@Composable () -> Unit)? {
    if (open.note.isEmpty()) return null
    return {
        DsNotice(
            open.note,
            tone = if (open.isAsked) Tone.WARNING else Tone.INFO,
            heading = words(if (open.isAsked) R.string.collect_office_asks else R.string.collect_office_wrote),
            icon = DsIcons.Flag
        )
    }
}
