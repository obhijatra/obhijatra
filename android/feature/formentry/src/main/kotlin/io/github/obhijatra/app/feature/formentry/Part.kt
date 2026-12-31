// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.foundation.layout.Row
import io.github.obhijatra.app.engine.api.Choice
import io.github.obhijatra.app.engine.api.EntryNode
import io.github.obhijatra.app.engine.api.FormNode
import io.github.obhijatra.app.engine.api.GroupNode
import io.github.obhijatra.app.engine.api.ListPart
import io.github.obhijatra.app.engine.api.NodeId
import io.github.obhijatra.app.engine.api.NoteNode
import io.github.obhijatra.app.engine.api.Page
import io.github.obhijatra.app.engine.api.PageKind
import io.github.obhijatra.app.engine.api.QuestionNode
import io.github.obhijatra.app.engine.api.QuestionType
import io.github.obhijatra.app.engine.api.RepeatNode

/** One line of a page. Only those on the screen are drawn, so a list of thousands costs no more than a short one. */
internal sealed interface Part {
    val key: String

    /** The heading of a page with several questions. */
    data class PageHeading(val node: FormNode?) : Part {
        override val key = "heading"
    }

    data class GroupHeading(val node: GroupNode, val depth: Int) : Part {
        override val key = "group ${node.id.value}"
    }

    data class Note(val note: NoteNode) : Part {
        override val key = keyOf(note.id)
    }

    data class Question(val question: QuestionNode, val isLast: Boolean) : Part {
        override val key = keyOf(question.id)
    }

    /** Above the rows of a long list: the search, and what is chosen already. */
    data class Search(val question: QuestionNode) : Part {
        override val key = "search ${question.id.value}"
    }

    /**
     * @property place where it stands in the list. Its key, because a value may stand there twice; and made only when
     * it is asked for, because a page with a list of thousands is laid out anew after every answer.
     */
    data class Row(val question: QuestionNode, val choice: Choice, val place: Int) : Part {
        override val key get() = "row ${question.id.value} $place"
    }

    /** What the overview of a repeat says above its cards. */
    data class About(val repeat: RepeatNode) : Part {
        override val key = "about ${repeat.id.value}"
    }

    data class Card(val repeat: RepeatNode, val entry: EntryNode) : Part {
        override val key = keyOf(entry.id)
    }

    /** An entry whose questions stand on the page themselves. */
    data class EntryHeading(val repeat: RepeatNode, val entry: EntryNode) : Part {
        override val key = keyOf(entry.id)
    }

    data class Add(val repeat: RepeatNode) : Part {
        override val key = addTo(repeat.id)
    }

    companion object {
        fun keyOf(id: NodeId) = "node ${id.value}"

        fun addTo(repeat: NodeId) = "add ${repeat.value}"
    }
}

/** What stands on a page, in order. [listed] are the choices of a long list that fit what is searched for. */
internal fun partsOf(page: Page, listed: (QuestionNode) -> List<Choice>): List<Part> = buildList {
    when (page.ref.kind) {
        PageKind.QUESTION -> page.nodes.forEach { put(it, 0, listed) }

        PageKind.REPEAT -> {
            val repeat = page.node as RepeatNode
            add(Part.About(repeat))
            repeat.entries.forEach { add(Part.Card(repeat, it)) }
            if (repeat.canChange) add(Part.Add(repeat))
        }

        PageKind.GROUP, PageKind.FORM -> {
            add(Part.PageHeading(page.node))
            page.nodes.forEach { put(it, 1, listed) }
        }
    }
    markLast()
}

private fun MutableList<Part>.put(node: FormNode, depth: Int, listed: (QuestionNode) -> List<Choice>) {
    if (!node.isVisible) return
    when (node) {
        is NoteNode -> add(Part.Note(node))

        is QuestionNode -> {
            // It only heads the columns of a table; as a list every row brings its own words.
            if (node.appearance.list == ListPart.LABELS) return
            add(Part.Question(node, isLast = false))
            if (hasOwnRows(node)) {
                add(Part.Search(node))
                listed(node).mapIndexedTo(this) { place, choice -> Part.Row(node, choice, place) }
            }
        }

        is GroupNode -> {
            if (node.label.said() != null) add(Part.GroupHeading(node, depth))
            node.children.forEach { put(it, depth + 1, listed) }
        }

        is RepeatNode -> {
            add(Part.About(node))
            node.entries.forEach { entry ->
                add(Part.EntryHeading(node, entry))
                entry.children.orEmpty().forEach { put(it, depth + 1, listed) }
            }
            if (node.canChange) add(Part.Add(node))
        }

        is EntryNode -> Unit
    }
}

/** The keyboard says "done" at the last question that is typed into. */
private fun MutableList<Part>.markLast() {
    val last = indexOfLast { it is Part.Question && it.question.isTyped }
    if (last >= 0) this[last] = (this[last] as Part.Question).copy(isLast = true)
}

internal val QuestionNode.isTyped: Boolean
    get() = !isReadOnly && when (type) {
        QuestionType.TEXT, QuestionType.INTEGER, QuestionType.DECIMAL, QuestionType.BARCODE,
        QuestionType.DATE, QuestionType.TIME, QuestionType.DATETIME, QuestionType.GEOPOINT -> true

        else -> false
    }
