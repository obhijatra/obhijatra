// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import androidx.compose.foundation.rememberScrollState
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.paneTitle
import androidx.compose.ui.semantics.semantics
import io.github.obhijatra.app.core.designsystem.DsEmpty
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsLoading
import io.github.obhijatra.app.core.designsystem.DsPage
import io.github.obhijatra.app.core.designsystem.DsScreen
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.errorWords
import io.github.obhijatra.app.core.strings.words

/** In place of everything else when what is stored on this phone cannot be opened. */
@Composable
internal fun StartFailedPage(code: String, onTryAgain: () -> Unit) {
    val heading = words(R.string.collect_start_failed)
    // Said by a screen reader, for which this page has no bar with a name.
    Page(Modifier.semantics { paneTitle = heading }) {
        DsEmpty(
            heading,
            text = errorWords(code, triesAgain = false),
            icon = DsIcons.Error,
            action = words(R.string.common_try_again),
            onAction = onTryAgain
        )
    }
}

/** Only on a phone that is so slow that the first picture had to go before there was anything to show. */
@Composable
internal fun StartingPage() = Page { DsLoading(words(R.string.common_loading)) }

@Composable
private fun Page(modifier: Modifier = Modifier, content: @Composable () -> Unit) {
    val scroll = rememberScrollState()
    DsScreen(topBar = {}, modifier, scroll = scroll) {
        DsPage(scroll = scroll) { content() }
    }
}
