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
 * that holds one offers it, so that the answer stays until a person changes it, or changes an answer that rules it out
 * for certain: a household of one village is no answer once another village is chosen.
 */
internal class OfferedChoices(private val model: FormModel, private val lists: ChoiceLists) {
    /** Choices that a list has lost, and what narrowed the list down when one of them was the answer. */
    private class Gone(val values: List<String>, val narrowed: Narrowing)

    private class Completed(val listed: LoadedChoices, val more: List<String>, val all: LoadedChoices)

    private val questions = model.form.layout.all().filterIsInstance<QuestionItem>().filter { it.isFromList }.toList()

    /** Answers that came into the record from elsewhere, until their questions apply. */
    private val arrived = IdentityHashMap<TreeElement, String>()
    private val gone = IdentityHashMap<TreeElement, Gone>()
    private val completed = IdentityHashMap<TreeElement, Completed>()
    private var isArriving = false

    /**
     * What narrowed the list down when each answer was right for the last time. It counts for those that do not apply
     * or are not in the record at this moment: meanwhile the person can change what rules them out.
     */
    val narrowed = IdentityHashMap<TreeElement, Narrowing>()

    /** What each question holds and its list leaves out for no other reason than that it is chosen: see [keep]. */
    private val kept = IdentityHashMap<TreeElement, List<String>>()

    /** For looking at the lists of many entries at one moment. */
    fun <T> whileNothingChanges(look: () -> T): T = lists.whileNothingChanges(look)

    /** The question goes on offering [values] as long as it holds them, although its list leaves out what is chosen. */
    fun keep(node: TreeElement, values: List<String>) {
        kept[node] = values
    }

    fun of(question: QuestionItem, node: TreeElement): LoadedChoices {
        val offered = listed(question, node)
        val held = kept[node]?.let { it.filter(heldIn(question, node)::contains) - offered.values }.orEmpty()
        return completed(question, offered, held, areGone = false)
    }

    /**
     * The choices of the list at this moment, with those that it had lost before the record was opened here. All choices
     * of a ranking have to be in its order, so there a lost one is offered only as long as [answer] holds it.
     */
    fun listed(question: QuestionItem, node: TreeElement, answer: List<String>? = null): LoadedChoices {
        val listed = lists.of(question, node.ref)
        // At these moments the lists are not yet what they will be, so nothing follows from what they lack.
        if (isArriving || model.form.watch.hidesNothing) {
            return completed(question, listed, lostFrom(listed, question, node))
        }
        if (arrived.isNotEmpty() && node.isRelevant) arrived.remove(node)?.let { settle(it, question, node, listed) }
        var more = (goneFrom(question, node) ?: return listed).values.filter { it !in listed }
        if (question.type == QuestionType.RANK) more = more.filter((answer ?: heldIn(question, node))::contains)
        val known = completed[node]
        if (known != null && known.listed === listed && known.more == more) return known.all
        return completed(question, listed, more).also { completed[node] = Completed(listed, more, it) }
    }

    private fun completed(
        question: QuestionItem,
        listed: LoadedChoices,
        more: List<String>,
        areGone: Boolean = true
    ): LoadedChoices {
        if (more.isEmpty()) return listed
        return WithMore(listed, more) { value, at -> lists.gone(question, value, at).copy(isGone = areGone) }
    }

    /** What the question offers beside its list, unless an answer rules it out at this moment. */
    private fun goneFrom(question: QuestionItem, node: TreeElement): Gone? =
        gone[node]?.takeUnless { it.narrowed.isRuledOut(lists.narrowing(question, node.ref)) }

    /**
     * Lets answers come into the record, below these nodes: from a draft or a finished record, or with an entry that
     * comes back. [work] makes the rules follow, and what it works out anew has not come with them.
     */
    fun arriving(below: List<TreeElement>, work: () -> Unit) {
        val brought = IdentityHashMap<TreeElement, String>()
        below.flatMap(Entries::fieldsIn).associateWithTo(brought, Values::written)
        isArriving = true
        try {
            work()
        } finally {
            isArriving = false
        }
        forEachAnswer(below) { question, node ->
            val answer = Values.written(node)
            if (brought[node] != answer) return@forEachAnswer
            if (node !in narrowed) narrowed[node] = narrowingOf(question, node)
            arrived[node] = answer
        }
    }

    /** For entries that are about to be taken out, but may come back. */
    fun leaving(below: List<TreeElement>) = forEachAnswer(below) { question, node ->
        val isSettled = arrived.remove(node) == null
        if (node !in narrowed || (isSettled && node.isRelevant)) narrowed[node] = narrowingOf(question, node)
    }

    /** For an answer to a question that applies, after its list has been asked for it. */
    fun noteNarrowing(question: QuestionItem, node: TreeElement) {
        if (Values.written(node).isNotEmpty()) narrowed[node] = lists.narrowing(question, node.ref)
    }

    private fun forEachAnswer(below: List<TreeElement>, act: (QuestionItem, TreeElement) -> Unit) {
        for (question in questions) {
            val ref = Places.refOf(question.ref)
            // Seen from an entry, a question that is outside of it would be found as well.
            val around = below.filter { question.ref.startsWith("${Places.generic(it.ref)}/") }
            for (node in around.flatMap { model.nodesAt(ref, it.ref) }) {
                if (Values.written(node).isNotEmpty()) act(question, node)
            }
        }
    }

    /** A question that does not apply is often hidden together with the answers that its list depends on. */
    private fun narrowingOf(question: QuestionItem, node: TreeElement): Narrowing =
        lists.narrowing(question, node.ref, alsoHidden = !node.isRelevant)

    /** Whether a list has lost a choice shows only when its question applies. */
    private fun settle(answer: String, question: QuestionItem, node: TreeElement, listed: LoadedChoices) {
        val then = narrowed[node] ?: return
        if (answer != Values.written(node) || then.isRuledOut(lists.narrowing(question, node.ref))) return
        val lost = lostFrom(listed, question, node)
        if (lost.isEmpty()) return
        val before = goneFrom(question, node)?.values.orEmpty()
        gone[node] = Gone((before + lost).distinct(), then)
        completed.remove(node)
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

/** The choices of a list, then those that are not in it. */
private class WithMore(
    private val listed: LoadedChoices,
    private val more: List<String>,
    private val choiceFor: (String, TreeReference) -> Choice
) : LoadedChoices {
    override val values: List<String> by lazy(LazyThreadSafetyMode.NONE) { listed.values + more }

    override fun contains(value: String): Boolean = value in listed || value in more

    override fun choices(language: String, at: TreeReference): List<Choice> =
        listed.choices(language, at) + more.map { choiceFor(it, at) }

    override fun choice(value: String, at: TreeReference): Choice? =
        if (value in more) choiceFor(value, at) else listed.choice(value, at)
}
