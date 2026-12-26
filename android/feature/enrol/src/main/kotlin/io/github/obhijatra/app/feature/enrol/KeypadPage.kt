// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import androidx.compose.foundation.ScrollState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens

/**
 * Words above, keys below. The keys stand at the foot of the screen, in reach of the thumb, and stay where they are
 * when a message appears above them. Where the screen is too small for both, all of it moves.
 *
 * @param scroll from [keysInSight], so that nobody has to look for the keys first.
 */
@Composable
internal fun KeypadPage(
    scroll: ScrollState,
    keys: @Composable ColumnScope.() -> Unit,
    content: @Composable ColumnScope.() -> Unit = {}
) {
    BoxWithConstraints(Modifier.fillMaxSize()) {
        val whole = maxHeight
        Box(Modifier.fillMaxSize().verticalScroll(scroll), contentAlignment = Alignment.TopCenter) {
            Column(
                Modifier
                    .widthIn(max = DsTokens.sizeSheetMax)
                    .fillMaxWidth()
                    .heightIn(min = whole)
                    .padding(horizontal = DsTokens.spacePage, vertical = DsTokens.space8),
                Arrangement.SpaceBetween
            ) {
                Column(verticalArrangement = Arrangement.spacedBy(DsTokens.space12), content = content)
                Column(
                    Modifier.fillMaxWidth().padding(top = DsTokens.space16),
                    Arrangement.spacedBy(DsTokens.space8),
                    Alignment.CenterHorizontally,
                    keys
                )
            }
        }
    }
}

/** Shows the end of the page, where the keys are, unless there is something above them to [readFirst]. */
@Composable
internal fun keysInSight(readFirst: Boolean): ScrollState {
    val scroll = rememberScrollState(if (readFirst) 0 else Int.MAX_VALUE)
    LaunchedEffect(readFirst) { scroll.scrollTo(if (readFirst) 0 else scroll.maxValue) }
    return scroll
}
