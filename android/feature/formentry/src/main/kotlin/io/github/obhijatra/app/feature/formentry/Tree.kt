// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import io.github.obhijatra.app.engine.api.EntryNode
import io.github.obhijatra.app.engine.api.FormNode
import io.github.obhijatra.app.engine.api.GroupNode
import io.github.obhijatra.app.engine.api.ListPart
import io.github.obhijatra.app.engine.api.QuestionNode
import io.github.obhijatra.app.engine.api.QuestionStatus
import io.github.obhijatra.app.engine.api.RepeatNode

internal val FormNode.children: List<FormNode>
    get() = when (this) {
        is GroupNode -> children
        is RepeatNode -> entries
        is EntryNode -> children.orEmpty()
        else -> emptyList()
    }

/** The questions from here down that apply now, without the rows that only head a table of choices. */
internal fun questionsIn(node: FormNode): List<QuestionNode> = when {
    !node.isRelevant -> emptyList()
    node is QuestionNode -> if (node.appearance.list == ListPart.LABELS) emptyList() else listOf(node)
    else -> node.children.flatMap(::questionsIn)
}

/** How an entry of a repeat stands. */
internal data class EntryDetails(
    val answers: Int,
    val missing: Int,
    val problems: Int,
    /** The first few that are answered, to tell one entry from the next. */
    val first: List<QuestionNode>
)

private const val TOLD = 4

internal fun detailsOf(entry: EntryNode): EntryDetails {
    val questions = questionsIn(entry)

    fun count(status: QuestionStatus) = questions.count { it.status == status }
    return EntryDetails(
        count(QuestionStatus.ANSWERED),
        count(QuestionStatus.MISSING),
        count(QuestionStatus.PROBLEM),
        questions.filter { it.isAnswered }.take(TOLD)
    )
}

private val NAME = Regex("""<(?:\w+:)?instanceName(?:\s[^>]*)?>([^<]*)</""")

/** The name that the form gives a record, out of the draft: no question shows it. */
internal fun nameOfRecord(xml: String): String? = NAME.findAll(xml).lastOrNull()?.groupValues?.get(1)
    ?.replace("&lt;", "<")?.replace("&gt;", ">")?.replace("&quot;", "\"")?.replace("&apos;", "'")
    ?.replace("&amp;", "&")?.trim()
    // Before its questions are answered, only what stands between the answers is left: " · ".
    ?.takeIf { it.any(Char::isLetterOrDigit) }
