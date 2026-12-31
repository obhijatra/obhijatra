// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.items
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsCard
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsStatus
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words

/** A record that came back with a request to change something: what was asked, and the answers it is about. */
@Composable
internal fun RequestPage(state: FillState, view: View) {
    val request = state.request ?: return
    val correction = state.correction ?: return
    Arriving(state, view) { 0 }
    Lines(view) {
        item("top") {
            Column(
                Modifier.pageWidth().padding(bottom = DsTokens.space8),
                Arrangement.spacedBy(DsTokens.space16)
            ) {
                Troubles(state)
                EndHeading(words(R.string.fill_request), view.focuses)
                RequestNote(correction)
            }
        }
        items(request.rows, { it.question.id.value }) { row ->
            RequestCard(row, Modifier.pageWidth().padding(top = DsTokens.space8)) {
                state.goTo(row.question.id, At.Question(row.question.id))
            }
        }
        item("all") {
            Box(Modifier.pageWidth().padding(top = DsTokens.space16)) {
                QuietButton(words(R.string.fill_request_all), state::browse, icon = DsIcons.ListAlt)
            }
        }
    }
}

@Composable
private fun RequestCard(row: RequestRow, modifier: Modifier, onOpen: () -> Unit) {
    val said = LocalContext.current.said(row.question)
    DsCard(modifier, onClick = onOpen) {
        Column(verticalArrangement = Arrangement.spacedBy(DsTokens.space4)) {
            Text(nameOf(row.question), color = Ds.colours.muted, style = DsType.body)
            Text(said.ifEmpty { words(R.string.fill_not_answered) }, style = DsType.titleS)
        }
        if (row.isChanged) DsStatus(words(R.string.fill_changed), tone = Tone.SUCCESS, icon = DsIcons.Edit)
    }
}
