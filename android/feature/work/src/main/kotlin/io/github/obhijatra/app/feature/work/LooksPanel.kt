// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.core.designsystem.Appearance
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsLabel
import io.github.obhijatra.app.core.designsystem.DsOption
import io.github.obhijatra.app.core.designsystem.DsSwitch
import io.github.obhijatra.app.core.designsystem.ownName
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.Language
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words

/**
 * The language, the colours and the size of the text on one sheet, for the menu of an open form: nobody has to leave
 * it when the sun begins to shine on the screen. The settings have the same, one line for each.
 */
@Composable
fun LooksPanel(looks: Looks, onChange: (Looks) -> Unit) {
    val appearance = looks.appearance
    val change = { next: Appearance -> onChange(looks.copy(appearance = next)) }
    Column(verticalArrangement = Arrangement.spacedBy(DsTokens.space24)) {
        OneOf(R.string.common_text_size, Appearance.TEXT_SIZES, appearance.textPercent, {
            formats().percent(it / 100.0)
        }) { change(appearance.copy(textPercent = it)) }
        OneOf(R.string.common_theme, COLOURS, appearance.dark, { words(colourWords(it)) }) {
            change(appearance.copy(dark = it))
        }
        DsSwitch(
            words(R.string.common_high_visibility),
            Ds.colours.highVisibility,
            { change(appearance.copy(highVisibility = it)) },
            supporting = words(R.string.common_high_visibility_hint),
            margin = 0.dp
        )
        OneOf(R.string.common_language, BANGLA_FIRST, looks.language, { ownName(it) }) {
            onChange(looks.copy(language = it))
        }
        if (looks.language == Language.BANGLA) {
            DsSwitch(
                words(R.string.common_digits_bengali),
                looks.banglaDigits,
                { onChange(looks.copy(banglaDigits = it)) },
                margin = 0.dp
            )
        }
    }
}

@Composable
private fun <T> OneOf(
    label: Int,
    all: List<T>,
    chosen: T,
    name: @Composable (T) -> CharSequence,
    onChoose: (T) -> Unit
) = Column(Modifier.selectableGroup(), Arrangement.spacedBy(DsTokens.space8)) {
    DsLabel(words(label))
    for (one in all) DsOption(name(one), one == chosen, { if (one != chosen) onChoose(one) })
}
