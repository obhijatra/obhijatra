// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.runtime.Composable
import androidx.compose.ui.platform.LocalContext
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words

/** What did not work, at the top of every screen of the form until it does. A column puts the space between. */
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
    form.answers.waitingFiles.forEach { file ->
        val why = context.wordsOf(file.failure ?: return@forEach, R.string.fill_save_failed_text)
        DsNotice(
            "$why ${words(R.string.android_form_file_waits_text)}",
            tone = Tone.ERROR,
            heading = words(R.string.android_form_file_waits, "question" to nameOf(file.question)),
            action = words(R.string.common_try_again),
            onAction = form.answers::keepWaitingSoon
        )
        if (form.answers.isKeeping(file.question.id)) {
            Working()
        } else {
            QuietButton(
                words(R.string.android_form_file_forget),
                { form.answers.forgetWaiting(file.question.id) },
                isDangerous = true
            )
        }
    }
    form.trouble?.let { DsNotice(context.words(it), tone = Tone.ERROR) }
}
