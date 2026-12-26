// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import android.content.Context
import androidx.annotation.StringRes
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.engine.api.Appearance
import io.github.obhijatra.app.engine.api.AskedQuestion
import io.github.obhijatra.app.engine.api.CaptureStyle
import io.github.obhijatra.app.engine.api.FormDefinition
import io.github.obhijatra.app.engine.api.QuestionType

/**
 * The questions of a form that this app cannot take an answer to yet, in its order. A form with an
 * [AskedQuestion.alwaysRequired] one among them cannot be finished here: say so before it is started, in the words
 * of [notYet].
 */
fun unsupported(definition: FormDefinition): List<AskedQuestion> =
    definition.questions.filter { missing(it.type, it.appearance) != null }

/** What to say about the questions that [unsupported] found; null when there are none. */
fun Context.notYet(questions: List<AskedQuestion>): String? {
    val kinds = questions.mapNotNull { missing(it.type, it.appearance) }.distinct().map { words(it) }
    if (kinds.isEmpty()) return null
    val isNeeded = questions.any { it.alwaysRequired }
    val advice = if (isNeeded) R.string.android_form_not_yet_required else R.string.android_form_not_yet_optional
    return "${words(R.string.android_form_not_yet, "what" to formats.list(kinds))} ${words(advice)}"
}

/** The name of what is missing; null when the question can be answered. */
@StringRes
internal fun missing(type: QuestionType, appearance: Appearance): Int? = when (type) {
    QuestionType.GEOTRACE -> R.string.android_question_line
    QuestionType.GEOSHAPE -> R.string.android_question_area
    QuestionType.AUDIO -> R.string.android_question_new_sound.takeIf { appearance.capture == CaptureStyle.NEW }
    QuestionType.VIDEO -> R.string.android_question_new_film.takeIf { appearance.capture == CaptureStyle.NEW }
    else -> null
}
