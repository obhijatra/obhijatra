// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateMapOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import io.github.obhijatra.app.engine.api.EntryNode
import io.github.obhijatra.app.engine.api.NodeId
import io.github.obhijatra.app.engine.api.PageKind
import io.github.obhijatra.app.engine.api.Removal
import io.github.obhijatra.app.engine.api.RepeatNode
import io.github.obhijatra.app.engine.api.Screen
import io.github.obhijatra.app.engine.api.Text

/** Adding, taking out and putting back the entries of repeats. */
internal class Entries(private val form: FillState) {
    private val session = form.session

    /** How the entries of the overview stand; worked out only for those that are seen, as there can be hundreds. */
    private val known = mutableStateMapOf<NodeId, EntryDetails>()

    /** An entry that holds answers and is about to go. */
    var asked by mutableStateOf<Asked?>(null)
        private set
    var undo by mutableStateOf<Undo?>(null)
        private set

    class Asked(val entry: EntryNode, val repeat: Text?, val answers: Int)

    class Undo(val entry: EntryNode, val repeat: Text?, internal val removal: Removal)

    fun details(entry: EntryNode): EntryDetails? = if (entry.children != null) detailsOf(entry) else known[entry.id]

    suspend fun look(entry: NodeId) {
        val node = session.node(entry) as? EntryNode ?: return
        known[entry] = detailsOf(node)
    }

    /** The first cards are ready when the overview appears, so that nothing jumps. */
    suspend fun preload(screen: Screen) {
        val page = screen.page?.takeIf { it.ref.kind == PageKind.REPEAT }
        val now = (page?.node as? RepeatNode)?.entries.orEmpty().map { it.id }
        known.keys.retainAll(now.toSet())
        (now.take(AT_ONCE) + known.keys.toList()).distinct().forEach { look(it) }
    }

    /** From the overview the person goes straight into the new entry; on a shared page it appears where it is. */
    fun add(repeat: NodeId) {
        form.countAgain()
        if (form.isShared) {
            form.turn {
                val added = session.addEntry(repeat)
                form.update(added.screen)
                form.look(At.Entry(repeat, added.entry, hasCome = true))
                form.changed()
            }
        } else {
            form.moveTo {
                val added = session.addEntry(repeat)
                form.changed()
                session.goTo(added.entry) ?: added.screen
            }
        }
    }

    /** Asks first when answers would go with it. */
    fun askToRemove(entry: EntryNode, repeat: Text?) = form.turn {
        // What was typed a moment ago counts as an answer, and must come back with the others.
        form.answers.commitAll()
        val now = session.node(entry.id) as? EntryNode ?: return@turn
        val answers = detailsOf(now).answers + detailsOf(now).problems
        if (answers == 0) removeNow(now, repeat) else asked = Asked(now, repeat, answers)
    }

    fun answer(yes: Boolean) {
        val now = asked ?: return
        asked = null
        if (yes) form.turn { removeNow(now.entry, now.repeat) }
    }

    private suspend fun removeNow(entry: EntryNode, repeat: Text?) {
        val removed = session.removeEntry(entry.id)
        form.countAgain()
        undo = Undo(entry, repeat, removed.removal)
        form.update(removed.screen)
        // The cards of an overview move up; on a page with other questions that would lead into the next entry.
        val cards = (form.view.page?.node as? RepeatNode)?.entries.orEmpty()
        val next = cards.getOrNull(minOf(entry.position - 1, cards.lastIndex))
        form.look(At.Entry(entry.repeat, next?.id, hasCome = false))
        form.changed()
    }

    /** Its files stay for as long as it can come back: see [undo]. */
    fun putBack() = form.turn {
        val (entry, removal) = undo?.let { it.entry to it.removal } ?: return@turn
        try {
            form.countAgain()
            val back = session.putBack(removal)
            form.update(back.screen)
            form.look(At.Entry(entry.repeat, back.entry, hasCome = true))
        } finally {
            undo = null
            form.changed()
        }
    }

    /** The time for putting it back is over: its files can go with the next save. */
    fun forgetUndo() {
        if (undo == null) return
        undo = null
        form.changed()
    }

    private companion object {
        const val AT_ONCE = 8
    }
}
