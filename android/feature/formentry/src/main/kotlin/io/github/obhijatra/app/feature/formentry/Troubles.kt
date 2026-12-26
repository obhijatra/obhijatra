// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.runtime.Composable
import androidx.compose.ui.platform.LocalContext
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words

/** What did not work, at the top of every screen of the form until it does. */
@Composable
internal fun Troubles(form: FillState) {
    val context = LocalContext.current
    form.save.failure?.let {
        DsNotice(
            context.wordsOf(it, R.string.fill_save_failed_text),
            tone = Tone.ERROR,
            heading = words(R.string.fill_save_failed),
            action = words(R.string.common_try_again),
            onAction = form::keepSoon
        )
    }
    form.finishFailure?.let {
        DsNotice(
            context.wordsOf(it, R.string.fill_save_failed_text),
            tone = Tone.ERROR,
            heading = words(R.string.fill_finish_failed)
        )
    }
    form.trouble?.let { DsNotice(context.words(it), tone = Tone.ERROR) }
}
