// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.ListPart
import io.github.obhijatra.app.engine.api.Problem
import io.github.obhijatra.app.engine.api.ProblemKind
import io.github.obhijatra.app.engine.api.QuestionStatus

/** Says what is wrong with an answer, by the rules of the form. */
internal class Judgement(private val model: FormModel, private val wordings: Wordings) {
    fun kindOf(question: LiveQuestion): ProblemKind? {
        val node = question.element
        if (question.item.isNote || !node.isRelevant) return null
        if (Values.written(node).isEmpty()) return if (node.isRequired) ProblemKind.REQUIRED else null
        val rule = model.form.checks[question.item.ref]?.constraint ?: return null
        return if (model.value(rule, node.ref) == true) null else ProblemKind.CONSTRAINT
    }

    fun problemOf(question: LiveQuestion): Problem? {
        val kind = kindOf(question) ?: return null
        val check = model.form.checks[question.item.ref]
        val message = if (kind == ProblemKind.REQUIRED) check?.requiredMessage else check?.constraintMessage
        return Problem(kind, wordings.text(message, question.element.ref))
    }

    fun statusOf(question: LiveQuestion): QuestionStatus = statusOf(question, kindOf(question))

    fun statusOf(question: LiveQuestion, problem: ProblemKind?): QuestionStatus = when {
        problem == ProblemKind.CONSTRAINT -> QuestionStatus.PROBLEM
        question.element.isRelevant && Values.written(question.element).isNotEmpty() -> QuestionStatus.ANSWERED
        problem == ProblemKind.REQUIRED -> QuestionStatus.MISSING
        else -> QuestionStatus.EMPTY
    }
}

/** The row that heads a table of choices. It is written as a question, but nobody answers it. */
internal val LiveQuestion.isTableHead: Boolean get() = item.appearance.list == ListPart.LABELS

/** Every question in [nodes] that can be answered now, in form order. */
internal fun questionsIn(nodes: List<LiveNode>): List<LiveQuestion> {
    val found = ArrayList<LiveQuestion>()

    fun visit(node: LiveNode) {
        if (!node.isRelevant) return
        if (node !is LiveQuestion) return node.children.forEach(::visit)
        if (!node.item.isNote && !node.isTableHead) found.add(node)
    }
    nodes.forEach(::visit)
    return found
}
