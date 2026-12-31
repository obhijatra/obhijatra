// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.EntryNode
import io.github.obhijatra.app.engine.api.FieldProblem
import io.github.obhijatra.app.engine.api.GroupNode
import io.github.obhijatra.app.engine.api.OutlineItem
import io.github.obhijatra.app.engine.api.Page
import io.github.obhijatra.app.engine.api.PageKind
import io.github.obhijatra.app.engine.api.PageRef
import io.github.obhijatra.app.engine.api.QuestionStatus
import io.github.obhijatra.app.engine.api.Screen
import io.github.obhijatra.app.engine.api.Summary

/** Shows pages, the outline and what is wrong, from the live form. */
internal class Overview(
    private val tree: LiveTree,
    private val pages: Pages,
    private val snapshots: Snapshots,
    private val wordings: Wordings,
    private val judgement: Judgement,
    private val canWrite: Boolean
) {
    fun screen(wantsPlace: Boolean): Screen {
        val all = pages.all()
        val page = pages.current()
        val place = pages.place(page)
        return Screen(
            page = page?.let(::pageOf),
            isFirst = place == 0,
            progress = if (page == null || all.isEmpty()) 1f else place.toFloat() / all.size,
            language = wordings.language,
            wantsPlace = wantsPlace
        )
    }

    private fun pageOf(page: LivePage): Page {
        val node = page.node
        val shown = when {
            node == null -> null
            page.kind == PageKind.REPEAT -> snapshots.overview(node as LiveRepeat)
            else -> snapshots.of(node)
        }
        val nodes = when {
            node == null -> snapshots.of(tree.nodes)
            shown is GroupNode -> shown.children
            shown is EntryNode -> shown.children.orEmpty()
            else -> listOfNotNull(shown)
        }
        return Page(refOf(page), shown, nodes, page.trail.map(snapshots::headingOf))
    }

    fun refOf(page: LivePage): PageRef {
        val item = page.node?.item
        val path = page.node?.let(snapshots::pathOf).orEmpty()
        return PageRef(page.node?.id, page.kind, path, item?.section, (item as? QuestionItem)?.question)
    }

    fun questionsOn(page: LivePage): List<LiveQuestion> = when {
        page.kind == PageKind.REPEAT -> emptyList()
        page.node == null -> questionsIn(tree.nodes)
        page.node is LiveQuestion -> questionsIn(listOf(page.node))
        else -> questionsIn(page.node.children)
    }

    /** Finds out what is wrong, and shows it to the person from now on. */
    fun check(questions: List<LiveQuestion>): List<FieldProblem> = questions.mapNotNull { question ->
        val problem = problemOf(question)
        question.isTold = problem != null
        problem
    }

    fun problems(): List<FieldProblem> = questionsIn(tree.nodes).mapNotNull(::problemOf)

    private fun problemOf(question: LiveQuestion): FieldProblem? {
        val problem = judgement.problemOf(question) ?: return null
        val page = pages.pageOf(question) ?: return null
        val label = snapshots.labelOf(question)
        return FieldProblem(question.id, snapshots.pathOf(question), label, refOf(page), problem.kind, problem.message)
    }

    fun outline(): List<OutlineItem> = ArrayList<OutlineItem>().also { addOutline(tree.nodes, 0, it) }

    private fun addOutline(nodes: List<LiveNode>, depth: Int, items: MutableList<OutlineItem>) {
        for (node in nodes) {
            val isSilent = node is LiveQuestion && (node.item.isNote || node.isTableHead)
            if (isSilent || !node.isVisible(canWrite)) continue
            val page = pages.pageOf(node)
            val label = snapshots.labelOf(node)
            val isListed = page != null && (node !is LiveGroup || label != null)
            if (page != null && isListed) {
                val status = (node as? LiveQuestion)?.let(judgement::statusOf)
                val position = (node as? LiveEntry)?.position
                items.add(
                    OutlineItem(
                        node.id,
                        snapshots.kindOf(node),
                        snapshots.pathOf(node),
                        label,
                        status,
                        position,
                        refOf(page),
                        depth
                    )
                )
            }
            addOutline(node.children, if (isListed) depth + 1 else depth, items)
        }
    }

    fun summary(): Summary {
        var answered = 0
        var notRelevant = 0
        var leftBlank = 0
        var problems = 0
        for (node in tree.nodes.everything()) {
            if (node !is LiveQuestion || node.item.isNote || node.isTableHead) continue
            if (!node.isRelevant) {
                notRelevant++
                continue
            }
            when (judgement.statusOf(node)) {
                QuestionStatus.ANSWERED -> answered++
                QuestionStatus.EMPTY -> leftBlank++
                QuestionStatus.MISSING, QuestionStatus.PROBLEM -> problems++
            }
        }
        return Summary(answered, notRelevant, leftBlank, problems)
    }
}
