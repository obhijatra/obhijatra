// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Choice
import io.github.obhijatra.app.engine.api.QuestionType
import java.util.IdentityHashMap
import org.javarosa.core.model.instance.TreeElement
import org.javarosa.core.model.instance.TreeReference

/**
 * What each question offers: the choices of its list, and those that its answer holds although the list has lost them
 * since the answer was given, such as a household that has been visited or a colleague who has left. Only the question
 * that holds one offers it, so that the answer stays until a person changes it.
 */
internal class OfferedChoices(private val model: FormModel, private val lists: ChoiceLists) {
    /** An answer that came with a record, and what the filter of its list looked at then. */
    private class Arrived(val answer: String, val given: List<List<String>>)

    private class Completed(val listed: LoadedChoices, val all: LoadedChoices)

    private val questions = model.form.layout.all().filterIsInstance<QuestionItem>().filter { it.isFromList }.toList()
    private val arrived = IdentityHashMap<TreeElement, Arrived>()
    private val gone = IdentityHashMap<TreeElement, List<String>>()
    private val completed = IdentityHashMap<TreeElement, Completed>()
    private var isArriving = false

    fun of(question: QuestionItem, node: TreeElement): LoadedChoices {
        val listed = lists.of(question, node.ref)
        if (isArriving) return completed(question, listed, lostFrom(listed, question, node))
        if (arrived.isNotEmpty() && node.isRelevant) arrived.remove(node)?.let { settle(it, question, node, listed) }
        val held = gone[node] ?: return listed
        val known = completed[node]
        if (known != null && known.listed === listed) return known.all
        return completed(question, listed, held.filter { it !in listed }).also {
            completed[node] = Completed(listed, it)
        }
    }

    private fun completed(question: QuestionItem, listed: LoadedChoices, more: List<String>): LoadedChoices =
        if (more.isEmpty()) listed else WithGone(listed, more) { value, at -> lists.gone(question, value, at) }

    /**
     * Lets answers come into the record, below these nodes, from a draft or a finished record. [work] makes the rules
     * follow.
     */
    fun arriving(below: List<TreeElement>, work: () -> Unit) {
        isArriving = true
        try {
            work()
        } finally {
            isArriving = false
        }
        for (question in questions) {
            val ref = Places.refOf(question.ref)
            for (node in below.flatMap { model.nodesAt(ref, it.ref) }) {
                val answer = Values.written(node)
                if (answer.isNotEmpty()) arrived[node] = Arrived(answer, lists.givenFor(question, node.ref))
            }
        }
    }

    /**
     * Whether a list has lost a choice shows only when its question applies. If a person has changed an answer by then
     * that the list depends on, the choice left the list because of that, and goes.
     */
    private fun settle(arrived: Arrived, question: QuestionItem, node: TreeElement, listed: LoadedChoices) {
        if (arrived.answer != Values.written(node) || arrived.given != lists.givenFor(question, node.ref)) return
        val lost = lostFrom(listed, question, node)
        if (lost.isNotEmpty()) gone[node] = lost
    }

    private fun lostFrom(listed: LoadedChoices, question: QuestionItem, node: TreeElement): List<String> =
        if (question.isFromList) heldIn(question, node).filter { it !in listed }.distinct() else emptyList()

    companion object {
        private val FROM_LISTS = setOf(QuestionType.SELECT_ONE, QuestionType.SELECT_MULTIPLE, QuestionType.RANK)

        /** Whether its answers are values of its choices. */
        val QuestionItem.isFromList: Boolean get() = choices != null && type in FROM_LISTS

        /** The values that answer the question now. */
        fun heldIn(question: QuestionItem, node: TreeElement): List<String> {
            val written = Values.written(node)
            return when {
                written.isEmpty() -> emptyList()
                question.type == QuestionType.SELECT_ONE -> listOf(written)
                else -> Answers.valuesIn(written)
            }
        }
    }
}

/** The choices of a list, then those that are no longer in it. */
private class WithGone(
    private val listed: LoadedChoices,
    private val gone: List<String>,
    private val choiceFor: (String, TreeReference) -> Choice
) : LoadedChoices {
    override val values: List<String> = listed.values + gone

    override fun contains(value: String): Boolean = value in listed || value in gone

    override fun choices(language: String, at: TreeReference): List<Choice> =
        listed.choices(language, at) + gone.map { choiceFor(it, at) }

    override fun choice(value: String, at: TreeReference): Choice? =
        if (value in gone) choiceFor(value, at) else listed.choice(value, at)
}
