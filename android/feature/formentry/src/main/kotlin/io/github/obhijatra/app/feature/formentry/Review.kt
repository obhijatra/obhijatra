// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.FormSession
import io.github.obhijatra.app.engine.api.NodeId
import io.github.obhijatra.app.engine.api.NodeKind
import io.github.obhijatra.app.engine.api.OutlineItem
import io.github.obhijatra.app.engine.api.ProblemKind
import io.github.obhijatra.app.engine.api.QuestionNode

/** What the end of the form says. */
internal data class Review(
    val answered: Int,
    val notRelevant: Int,
    val leftBlank: Int,
    val problems: List<Listed>,
    /** Questions and fields with a rule that cannot be worked out: a mistake in the form, not of the person. */
    val failed: List<String>,
    /** The form asks something at all. */
    val hasQuestions: Boolean
) {
    val skipped: Int get() = notRelevant + leftBlank
}

/** So many mistakes are shown with the number that was entered; for more it would take too long to look. */
private const val WITH_ANSWER = 30

internal suspend fun reviewOf(session: FormSession, answers: Answers): Review {
    val outline = session.outline()
    val place = outline.withIndex().associate { (i, item) -> item.id to i }
    val found = session.problems()
    val listed = found.mapIndexed { i, problem ->
        val isShown = i < WITH_ANSWER && problem.kind == ProblemKind.CONSTRAINT
        val answer = if (isShown) (session.node(problem.question) as? QuestionNode)?.answer else null
        listed(problem, answers.unread(problem.question), answer, entriesAround(problem.path, outline))
    }
    val more = answers.unreadAmong(place.keys - found.mapTo(HashSet()) { it.question }).map { id ->
        val item = outline[place.getValue(id)]
        val fault = Fault(null, answers.unread(id)!!.words)
        val field = item.path.substringAfterLast('/')
        Listed(id, item.page, item.label, field, fault, entriesAround(item.path, outline))
    }
    val summary = session.summary()
    return Review(
        summary.answered,
        summary.notRelevant,
        // Text that cannot be read is a problem, and not left blank.
        (summary.leftBlank - more.size).coerceAtLeast(0),
        (listed + more).sortedBy { place[it.question] ?: Int.MAX_VALUE },
        failedRules(session),
        outline.any { it.kind == NodeKind.QUESTION }
    )
}

/** The same rule in each entry of a repeat is one mistake. A field that nobody sees goes by its name in the form. */
private suspend fun failedRules(session: FormSession): List<String> =
    session.ruleErrors().map { it.path }.distinctBy { it.replace(POSITION, "") }.map { path ->
        session.find(path)?.let(::nameOf) ?: path.substringAfterLast('/')
    }

private val POSITION = Regex("""\[\d+]""")

/** The entries that a question stands in, outermost first. */
private fun entriesAround(path: String, outline: List<OutlineItem>): List<EntrySpot> {
    if ('[' !in path) return emptyList()
    val around = outline.filter { it.kind == NodeKind.ENTRY && path.startsWith(it.path + "/") }
    return around.map { entry ->
        val repeat = outline.find { it.kind == NodeKind.REPEAT && it.path == entry.path.substringBeforeLast('[') }
        val own = entry.label?.takeIf { it.plain.isNotBlank() && it.plain != repeat?.label?.plain }
        EntrySpot(repeat?.label, entry.position ?: 1, name = own)
    }
}

/** The questions that the office wrote about, with what they said when the record came back. */
internal data class Request(val rows: List<RequestRow>)

internal data class RequestRow(val question: QuestionNode, val before: Answer?) {
    val isChanged: Boolean get() = question.answer != before
}

internal suspend fun requestOf(session: FormSession, paths: List<String>, last: Request?): Request {
    val before: Map<NodeId, Answer?>? = last?.rows?.associate { it.question.id to it.before }
    val questions = paths.mapNotNull { session.find(it) }.flatMap(::questionsIn).distinctBy { it.id }
    return Request(
        questions.map { RequestRow(it, if (before != null && it.id in before) before[it.id] else it.answer) }
    )
}
