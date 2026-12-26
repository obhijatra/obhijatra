// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.api

/** What stands on the screen, and where that is in the form. */
data class Screen(
    /** Null at the end of the form, where the person reviews and finalises. */
    val page: Page?,
    /** There is nothing to go back to. */
    val isFirst: Boolean,
    /** Share of the pages passed, from 0 to 1. */
    val progress: Float,
    /** The name of the form's language in use; empty when the form names none. */
    val language: String,
    /** The form takes the place now, without asking a question: see [FormSession.putPlace]. */
    val wantsPlace: Boolean
)

enum class PageKind {
    /** One question or note. */
    QUESTION,

    /** A field list, whose questions stand together; it belongs to a group or an entry of a repeat. */
    GROUP,

    /** The overview of a repeat's entries. */
    REPEAT,

    /** Everything at once. */
    FORM
}

data class Page(
    val ref: PageRef,
    /** The question, note, group, entry or repeat the page is for; null for the whole form at once. */
    val node: FormNode?,
    /** What the page shows, in order. */
    val nodes: List<FormNode>,
    /** Groups, repeats and entries the page is in, outermost first. */
    val trail: List<Heading>
) {
    /** Every question on the page that can be answered now. */
    val questions: List<QuestionNode>
        get() = if (ref.kind == PageKind.REPEAT) emptyList() else questionsIn(nodes)

    private fun questionsIn(nodes: List<FormNode>): List<QuestionNode> = nodes.flatMap { node ->
        when {
            !node.isRelevant -> emptyList()
            node is QuestionNode -> if (node.appearance.list == ListPart.LABELS) emptyList() else listOf(node)
            node is GroupNode -> questionsIn(node.children)
            node is RepeatNode -> questionsIn(node.entries)
            node is EntryNode -> questionsIn(node.children.orEmpty())
            else -> emptyList()
        }
    }
}

/** Names a page without working out what is on it. */
data class PageRef(
    /** The node it is for; null for the whole form at once. */
    val id: NodeId?,
    val kind: PageKind,
    /** The path of that node; empty for the whole form. */
    val path: String,
    /** The page's place in form order. It does not change with the answers; null for notes and overviews. */
    val section: Int?,
    val question: Int?
)

/** A group, repeat or entry around a page. */
data class Heading(
    val id: NodeId,
    val kind: NodeKind,
    val path: String,
    val label: Text?,
    /** For an entry of a repeat, 1 for the first. */
    val position: Int?
)

enum class NodeKind { GROUP, REPEAT, ENTRY, NOTE, QUESTION }

/** What happened on Next. */
sealed interface Move {
    val screen: Screen

    data class Moved(override val screen: Screen) : Move

    /** Nothing moved: these have to be put right first. They are shown on [screen]. */
    data class Problems(override val screen: Screen, val problems: List<FieldProblem>) : Move

    /**
     * The last entry of a repeat is done: ask whether to add another, then [FormSession.addEntry] or
     * [FormSession.next] with this repeat to leave.
     */
    data class AddAnother(override val screen: Screen, val repeat: RepeatRef) : Move
}

data class RepeatRef(val id: NodeId, val path: String, val label: Text?, val entries: Int)

data class EntryAdded(val entry: NodeId, val screen: Screen)

data class EntryRemoved(val removal: Removal, val screen: Screen)

/** An entry that was taken out, for [FormSession.putBack] in the same session. */
interface Removal

data class FieldProblem(
    val question: NodeId,
    val path: String,
    val label: Text?,
    val page: PageRef,
    val kind: ProblemKind,
    val message: Text?
)

data class OutlineItem(
    val id: NodeId,
    val kind: NodeKind,
    val path: String,
    val label: Text?,
    /** For a question. */
    val status: QuestionStatus?,
    /** For an entry of a repeat, 1 for the first. */
    val position: Int?,
    val page: PageRef,
    val depth: Int
)

data class Summary(val answered: Int, val notRelevant: Int, val leftBlank: Int, val problems: Int)
