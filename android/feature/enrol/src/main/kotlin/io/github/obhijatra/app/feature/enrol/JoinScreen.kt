// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import io.github.obhijatra.app.core.designsystem.ButtonKind
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words

data class JoinState(
    val step: Step,
    /** Somebody works on this phone already, so this is about one more person. */
    val others: Boolean = false,
    /** The office has removed whoever worked here last, and nothing else would tell them why they are here. */
    val emptied: Boolean = false
)

interface JoinActions {
    fun back()

    fun scan()

    fun type()
}

/** How to connect this phone with the server of an organisation: by scanning, or by typing. */
@Composable
fun JoinScreen(state: JoinState, actions: JoinActions) {
    StepPage(state.step, words(R.string.collect_join), actions::back) {
        if (state.emptied) EmptiedNotice()
        Text(words(if (state.others) R.string.collect_join_intro_more else R.string.collect_join_intro))
        Column(Modifier.padding(vertical = DsTokens.space8), Arrangement.spacedBy(DsTokens.space12)) {
            DsButton(
                words(R.string.collect_join_scan),
                actions::scan,
                kind = ButtonKind.FILLED,
                icon = DsIcons.QrCodeScanner,
                wide = true
            )
            DsButton(words(R.string.collect_join_by_hand), actions::type, wide = true)
        }
        Text(words(R.string.collect_join_where), color = Ds.colours.muted, style = DsType.caption)
    }
}

@Composable
internal fun EmptiedNotice() = DsNotice(
    words(R.string.collect_emptied_text),
    tone = Tone.WARNING,
    heading = words(R.string.collect_emptied)
)
