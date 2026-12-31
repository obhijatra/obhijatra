// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import io.github.obhijatra.app.core.designsystem.DsSaid
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.NodeId
import io.github.obhijatra.app.engine.api.QuestionNode
import io.github.obhijatra.app.engine.api.QuestionType
import kotlin.math.roundToInt
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.first

/** Something that is only seen: the person is not at the question any more, or pressed a button beside it. */
internal class News(val question: NodeId, val kind: Kind) {
    /** Not again when the phone is turned, or after something else has covered the form. */
    var isTold = false

    enum class Kind {
        /** By a button, or read from what was typed. */
        CAME,
        GONE,
        WRONG
    }
}

private val READ_BACK = setOf(QuestionType.DATE, QuestionType.TIME, QuestionType.DATETIME, QuestionType.GEOPOINT)

/** What was understood may differ from what was typed, or a button counts. */
internal val QuestionNode.isReadBack: Boolean get() = type in READ_BACK || appearance.counter

/**
 * Says what has just happened to an answer. It stands beside the page and not at the question, so that nothing has to
 * be moved into sight for it.
 */
@Composable
internal fun JustHappened(form: FillState, modifier: Modifier) {
    val news = form.answers.news
    val words = news?.let { form.inWords(it) }.orEmpty()
    var isSettled by remember { mutableStateOf(false) }
    LaunchedEffect(Unit) {
        delay(AFTER_THE_QUESTION)
        isSettled = true
    }
    key(news) {
        var isDue by remember { mutableStateOf(false) }
        LaunchedEffect(Unit) {
            if (news == null || news.isTold) return@LaunchedEffect
            // The camera had covered the form: first the question is told once more, which would drown this.
            snapshotFlow { isSettled }.first { it }
            news.isTold = true
            isDue = words.isNotEmpty()
        }
        DsSaid(if (isDue) words else "", modifier)
    }
}

private const val AFTER_THE_QUESTION = 500L

@Composable
private fun FillState.inWords(news: News): String {
    val question = questionNow(news.question) ?: return ""
    val asked = Asked(this, question, view.focuses, !isShared)
    val answer = asked.answer
    return when (news.kind) {
        News.Kind.GONE -> if (answer == null) words(R.string.fill_not_answered) else ""

        News.Kind.WRONG -> asked.fault()?.let { "${words(R.string.common_error_prefix)} $it" }.orEmpty()

        News.Kind.CAME -> when {
            // What the screen does not show is not said either.
            answer is Answer.Text && (question.appearance.hidden || question.appearance.masked) ->
                words(R.string.fill_scanned)

            answer is Answer.Place -> listOfNotNull(
                words(R.string.fill_place_recorded),
                answer.point.accuracy?.takeIf { it > 0 }?.let { words(R.string.fill_accuracy, "n" to it.roundToInt()) }
            ).joinToString()

            else -> LocalContext.current.said(question, answer)
        }
    }
}
