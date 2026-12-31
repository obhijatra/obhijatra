// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.paneTitle
import androidx.compose.ui.semantics.semantics
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsCard
import io.github.obhijatra.app.core.designsystem.DsIcon
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsMark
import io.github.obhijatra.app.core.designsystem.DsOption
import io.github.obhijatra.app.core.designsystem.DsPage
import io.github.obhijatra.app.core.designsystem.DsScreen
import io.github.obhijatra.app.core.designsystem.DsSheet
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.ownName
import io.github.obhijatra.app.core.designsystem.spokenIn
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.Language
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words

/**
 * The very first screen. The question stands there in both languages, because the phone may be set to one that its
 * owner does not read.
 */
@Composable
fun LanguageScreen(onChoose: (Language) -> Unit) {
    val scroll = rememberScrollState()
    val name = words(R.string.common_product_name)
    // The way back from joining leads here too. Without a bar the screen has to say its name by itself.
    DsScreen(topBar = {}, Modifier.semantics { paneTitle = name }, scroll = scroll) {
        DsPage(scroll = scroll, gap = DsTokens.space12) {
            DsMark(Modifier.padding(top = DsTokens.space16))
            Text(
                name,
                Modifier.padding(top = DsTokens.space12).semantics { heading() },
                style = DsType.headlineL
            )
            Text(words(R.string.collect_about_what), color = Ds.colours.muted, style = DsType.bodyL)
            // Not more room than this: on a small phone with large text the second language must still look in.
            Column(Modifier.padding(top = DsTokens.space24, bottom = DsTokens.space4)) {
                Question(R.string.android_language_ask_bangla, Language.BANGLA)
                Question(R.string.android_language_ask_english, Language.ENGLISH)
            }
            // Bangla first: whoever reads only Bangla should not have to look past a word they cannot read.
            for (language in listOf(Language.BANGLA, Language.ENGLISH)) {
                DsCard(onClick = { onChoose(language) }) {
                    Row(verticalAlignment = Alignment.CenterVertically) {
                        Text(ownName(language), Modifier.weight(1f), style = DsType.title)
                        DsIcon(DsIcons.ChevronRight, colour = Ds.colours.muted)
                    }
                }
            }
            Column(Modifier.padding(top = DsTokens.space12), Arrangement.spacedBy(DsTokens.space4)) {
                Text(words(R.string.android_language_later), color = Ds.colours.muted, style = DsType.body)
                Text(words(R.string.android_nothing_sent), color = Ds.colours.muted, style = DsType.body)
            }
        }
    }
}

@Composable
private fun Question(words: Int, language: Language) =
    Text(words(words).spokenIn(language), Modifier.semantics { heading() }, style = DsType.title)

/** The same choice later on, for somebody at a locked phone who reads the other language. */
@Composable
internal fun LanguageSheet(shown: Language, onChoose: (Language) -> Unit, onDismiss: () -> Unit) {
    DsSheet(words(R.string.common_language), onDismiss) {
        Column(Modifier.fillMaxWidth().selectableGroup(), Arrangement.spacedBy(DsTokens.space12)) {
            for (language in listOf(Language.BANGLA, Language.ENGLISH)) {
                DsOption(ownName(language), language == shown, { onChoose(language) })
            }
        }
    }
}
