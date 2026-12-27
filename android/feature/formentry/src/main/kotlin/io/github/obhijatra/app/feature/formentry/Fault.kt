// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import android.content.Context
import androidx.annotation.StringRes
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.errorWords
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.FieldProblem
import io.github.obhijatra.app.engine.api.FormErrorCode
import io.github.obhijatra.app.engine.api.FormException
import io.github.obhijatra.app.engine.api.NodeId
import io.github.obhijatra.app.engine.api.PageRef
import io.github.obhijatra.app.engine.api.ProblemKind
import io.github.obhijatra.app.engine.api.QuestionNode
import io.github.obhijatra.app.engine.api.Text

/** Text in a field that is no answer, or an answer that the form does not take. The record holds neither. */
internal data class Unread(@param:StringRes val words: Int, val isTold: Boolean)

/** What is wrong with an answer: in the form's own words, or else in ours. */
internal data class Fault(
    val message: Text?,
    @param:StringRes val words: Int,
    /** The number that was entered, which may stand far from the message. */
    val entered: Double? = null
)

internal fun faultOf(question: QuestionNode, unread: Unread?): Fault? {
    if (unread != null) return Fault(null, unread.words).takeIf { unread.isTold }
    val problem = question.error ?: return null
    return faultOf(problem.kind, problem.message, question.answer)
}

private fun faultOf(kind: ProblemKind, message: Text?, answer: Answer?) = Fault(
    message?.takeIf { it.plain.isNotBlank() },
    if (kind == ProblemKind.REQUIRED) R.string.fill_answer_missing else R.string.fill_answer_not_accepted,
    (answer as? Answer.Number)?.value?.takeIf { kind == ProblemKind.CONSTRAINT }
)

internal fun Context.words(fault: Fault): String {
    val said = fault.message?.plain ?: words(fault.words)
    val entered = fault.entered ?: return said
    return "$said ${words(R.string.fill_you_entered, "value" to formats.digits(plainNumber(entered)))}"
}

/** A mistake as the end of the form and the top of a page list it. */
internal data class Listed(
    val question: NodeId,
    val page: PageRef?,
    val label: Text?,
    val field: String,
    val fault: Fault,
    /** "Rahima", for a question that is asked about each entry. */
    val entries: List<EntrySpot> = emptyList()
)

internal fun listed(problem: FieldProblem, unread: Unread?, answer: Answer?, entries: List<EntrySpot>) = Listed(
    problem.question,
    problem.page,
    problem.label,
    problem.path.substringAfterLast('/'),
    if (unread != null) Fault(null, unread.words) else faultOf(problem.kind, problem.message, answer),
    entries
)

/** Something that did not work while filling in, told above the question until the next thing works. */
internal data class Trouble(
    @param:StringRes val words: Int,
    val values: List<Pair<String, Any>> = emptyList(),
    /** What went wrong in the app around the form, for `errorWords`. */
    val code: String? = null
) {
    companion object {
        fun of(e: Exception): Trouble = when ((e as? FormException)?.code) {
            FormErrorCode.RULE_TOO_SLOW -> Trouble(R.string.android_form_trouble_slow)

            FormErrorCode.REPEAT_FULL -> Trouble(
                R.string.errors_repeat_full,
                listOf("most" to (e.details["most"]?.toIntOrNull() ?: 0))
            )

            else -> Trouble(R.string.fill_finish_failed, code = (e as? HostProblem)?.code)
        }
    }
}

internal fun Context.words(trouble: Trouble): String =
    trouble.code?.let { errorWords(it, triesAgain = false) } ?: words(trouble.words, *trouble.values.toTypedArray())

/** The words of whatever the app around the form could not do. */
internal fun Context.wordsOf(e: Exception, @StringRes otherwise: Int): String =
    (e as? HostProblem)?.let { errorWords(it.code, triesAgain = false) } ?: words(otherwise)

private val REASONS = mapOf(
    FormErrorCode.FORM_TOO_LARGE to R.string.fill_open_unsafe,
    FormErrorCode.FORM_TOO_DEEP to R.string.fill_open_unsafe,
    FormErrorCode.FORM_HAS_DOCTYPE to R.string.fill_open_unsafe,
    FormErrorCode.FORM_PATTERN_UNSAFE to R.string.errors_form_pattern_unsafe,
    FormErrorCode.FORM_PATTERN to R.string.fill_open_pattern,
    FormErrorCode.RULE_TOO_SLOW to R.string.errors_rule_too_slow,
    FormErrorCode.FORM_FUNCTION_MISSING to R.string.fill_open_function,
    FormErrorCode.FORM_FILE_MISSING to R.string.fill_open_file,
    FormErrorCode.FORM_FILE_UNREADABLE to R.string.fill_open_file,
    FormErrorCode.RECORD_NOT_XML to R.string.fill_open_record,
    FormErrorCode.RECORD_WRONG_FORM to R.string.fill_open_record
)

/** Why a form or a record did not open, for the person who wanted to fill it in. */
fun Context.openingProblem(e: FormException): String =
    words(REASONS[e.code] ?: R.string.fill_open_broken, *e.details.toList().toTypedArray())

/** What the words of [openingProblem] leave out: which rule, question or file of the form it is about. */
fun supportDetails(e: FormException): String = e.message.orEmpty().take(MOST_DETAILS)

private const val MOST_DETAILS = 500
