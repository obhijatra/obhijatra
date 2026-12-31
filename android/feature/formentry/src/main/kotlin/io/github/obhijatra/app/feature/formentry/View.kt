// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.ui.semantics.getOrNull
import io.github.obhijatra.app.engine.api.FormDefinition
import io.github.obhijatra.app.engine.api.NodeId
import io.github.obhijatra.app.engine.api.NodeKind
import io.github.obhijatra.app.engine.api.Page
import io.github.obhijatra.app.engine.api.PageRef
import io.github.obhijatra.app.engine.api.Screen
import io.github.obhijatra.app.engine.api.Text

/** What fills the screen. */
internal enum class Stand {
    /** What the office asked for, and the answers it is about. */
    REQUEST,
    PAGE,

    /** After the last question: how much was answered and what is wrong. */
    END,
    FINISHED
}

/** One screen, whole, so that the one that slides away still shows what it showed. */
internal data class View(
    val stand: Stand,
    val screen: Screen,
    val spot: Spot = Spot(),
    /** How far one has scrolled here, and where the focus can go. Both stay when the phone is turned. */
    val list: LazyListState = LazyListState(),
    val focuses: Focuses = Focuses()
) {
    val page: Page? get() = screen.page.takeIf { stand == Stand.PAGE }

    /** The same for as long as the person is in one place, whatever changes there. */
    val key: String = stand.name + screen.page?.ref?.takeIf { stand == Stand.PAGE }?.let { it.kind.name + it.path }
}

/** "Section 2 of 3 · Household member 2 of 4 · Question 5" */
internal data class Spot(
    val section: Int? = null,
    /** Null when it is not certain. */
    val sections: Int? = null,
    val entries: List<EntrySpot> = emptyList(),
    val question: Int? = null,
    /** The names of the groups and entries around, which the question alone does not tell. */
    val around: List<Text> = emptyList()
)

internal data class EntrySpot(
    /** What the form calls the entries, such as "Household member". */
    val label: Text?,
    val position: Int,
    val of: Int = 0,
    /** What it calls this one, such as "Rahima". */
    val name: Text? = null
)

/** How many entries a repeat has, for the line that says where one is. */
internal class EntryCounts(private val ask: suspend (NodeId) -> Int) {
    private val known = HashMap<NodeId, Int>()

    fun learn(repeat: NodeId, entries: Int) {
        known[repeat] = entries
    }

    fun forget() = known.clear()

    suspend fun of(repeat: NodeId): Int = known.getOrPut(repeat) { ask(repeat) }
}

internal suspend fun spotOf(page: Page, sections: Int, counts: EntryCounts): Spot {
    val trail = page.trail
    val entries = trail.mapIndexedNotNull { i, heading ->
        val repeat = trail.getOrNull(i - 1)?.takeIf { heading.kind == NodeKind.ENTRY } ?: return@mapIndexedNotNull null
        EntrySpot(repeat.label, heading.position ?: 1, counts.of(repeat.id))
    }
    val around = trail.mapIndexedNotNull { i, heading ->
        val label = heading.label?.takeIf { it.plain.isNotBlank() }
        when (heading.kind) {
            NodeKind.GROUP -> label

            // Its place in the list is said already; what is left is a name of its own, such as "Rahima".
            NodeKind.ENTRY -> label?.takeIf { it.plain != trail.getOrNull(i - 1)?.label?.plain }

            else -> null
        }
    }
    val section = page.ref.section.takeIf { sections > 1 }
    return Spot(section, sections.takeIf { it >= (section ?: 0) }, entries, page.ref.question, around)
}

/** How many groups and repeats the form has at the top, as far as its questions and pages tell. */
internal fun sectionsOf(definition: FormDefinition, pages: List<PageRef>): Int {
    val withQuestions = definition.questions.filter { '/' in it.field }.distinctBy { it.field.substringBefore('/') }
    return maxOf(withQuestions.size, pages.maxOfOrNull { it.section ?: 0 } ?: 0)
}

/** Where the focus and the reading begin after something has happened. Each one is new, also if it says the same. */
internal class Arrival(val at: At, val isForward: Boolean = true) {
    /** A phone that is turned draws everything anew, but the person has not gone anywhere. */
    var isHandled = false
}

internal sealed interface At {
    /** The words of the question or the heading of the page. */
    data object Top : At

    /** One question on a page of several. */
    data class Question(val id: NodeId) : At

    /**
     * What stands where an entry has come or gone, null for the button that adds one. Whoever touches the screen sees
     * it, and nothing moves for them.
     */
    data class Entry(val repeat: NodeId, val id: NodeId?, val hasCome: Boolean) : At

    /** Where a mistake is put right: the field with the keyboard, or the words that say what is wrong. */
    data class Fault(val id: NodeId) : At

    /** The list of mistakes: at the end, or above several questions. */
    data object Problems : At
}
