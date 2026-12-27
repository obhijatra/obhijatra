// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.QuestionType
import io.github.obhijatra.app.engine.javarosa.OfferedChoices.Companion.heldIn
import java.util.IdentityHashMap
import org.javarosa.core.model.instance.TreeElement
import org.javarosa.core.model.instance.TreeReference

/** Something that was written, and with it the fields that were worked out because of it. */
internal class Change(
    val ref: TreeReference,
    val place: String,
    val fields: Set<String>,
    /** The rules for it look at other entries, or at a total that others look at again. */
    val reachesOthers: Boolean
)

/** What the answer to a question has to become, because its list has changed. */
internal class Correction(val node: TreeElement, val text: String)

/**
 * Keeps the answers to what their lists offer at every moment: a village that is not in the district, or a person who
 * has another name now, is no answer. What was answered is remembered, and counts again as soon as the list offers it
 * again, as long as nobody has answered anew.
 */
internal class ListAnswers(private val model: FormModel, private val choices: OfferedChoices) {
    /** What was answered, while only [left] of it is in the record. */
    private class Remembered(val given: List<String>, val left: String)

    private val remembered = IdentityHashMap<TreeElement, Remembered>()
    private val watchers = model.form.layout.all().filterIsInstance<QuestionItem>()
        .filter { with(OfferedChoices) { it.isFromList } }.map(::ListWatcher).toList()

    /** The question at [node] was answered, by a person or by the form. */
    fun forget(node: TreeElement) {
        remembered.remove(node)
    }

    /** The form has just worked out these fields by itself, in all entries or in those that [from] is in. */
    fun forgetWorkedOut(fields: Set<String>, from: TreeReference = TreeReference.rootRef()) {
        if (remembered.isEmpty() || fields.isEmpty()) return
        remembered.keys.removeAll { node ->
            val field = Places.generic(node.ref)
            field in fields && isPartOf(node.ref, Places.refOf(field).contextualize(from))
        }
    }

    private fun isPartOf(place: TreeReference, entries: TreeReference): Boolean = (0 until place.size()).all {
        entries.getMultiplicity(it) in setOf(TreeReference.INDEX_UNBOUND, place.getMultiplicity(it))
    }

    /**
     * Looks at all lists that can have changed by [changes], or at every list when that can be anything. An answer that
     * goes can be what other lists follow, so [correct] writes and gives what has changed by that.
     */
    fun follow(changes: List<Change>?, correct: (List<Correction>) -> List<Change>?) =
        follow(if (changes == null) everywhere() else watchers.associateWith { it.placesAfter(changes) }, correct)

    /** New entries are choices at once when the form itself gives them their values. */
    fun followEntriesOf(repeat: String, correct: (List<Correction>) -> List<Change>?) =
        follow(everywhere().filterKeys { it.lists("$repeat/") }, correct)

    private fun everywhere() = watchers.associateWith { setOf(it.ref) }

    private fun follow(first: Map<ListWatcher, Set<TreeReference>>, correct: (List<Correction>) -> List<Change>?) {
        val losses = IdentityHashMap<TreeElement, Int>()
        var places = first
        repeat(MOST_IN_A_ROW) {
            val corrections = choices.whileNothingChanges { correctionsAt(places, losses) }
            if (corrections.isEmpty()) return
            for ((correction, given) in corrections) remember(correction, given)
            val changes = correct(corrections.map { it.first })
            places = if (changes == null) everywhere() else watchers.associateWith { it.placesAfter(changes) }
        }
    }

    private fun remember(correction: Correction, given: List<String>) {
        val (node, left) = correction.node to correction.text
        if (left == given.joinToString(" ")) remembered.remove(node) else remembered[node] = Remembered(given, left)
    }

    /** All that is wrong at one moment, each with what was answered. */
    private fun correctionsAt(
        places: Map<ListWatcher, Set<TreeReference>>,
        losses: MutableMap<TreeElement, Int>
    ): List<Pair<Correction, List<String>>> = places.flatMap { (watcher, refs) ->
        refs.flatMap(model::nodesAt).mapNotNull { node ->
            val held = heldIn(watcher.question, node)
            val given = remembered[node]?.takeIf { it.left == Values.written(node) }?.given ?: held
            if (given.isEmpty() || !node.isRelevant) return@mapNotNull null
            val right = rightOf(given, watcher.question, node).let { right ->
                // A list that loses what is chosen from it, and offers it again when it is not, has no end.
                if ((losses[node] ?: 0) < MOST_LOSSES) right else right.filter { it in held }
            }
            choices.noteNarrowing(watcher.question, node)
            if (right == held) return@mapNotNull null
            if (!right.containsAll(held)) losses[node] = (losses[node] ?: 0) + 1
            Correction(node, right.joinToString(" ")) to given
        }
    }

    /**
     * A ranking is about all choices of its list. When one has left it or joined it, what is left would be an order
     * that nobody gave, so the question is asked again.
     */
    private fun rightOf(given: List<String>, question: QuestionItem, node: TreeElement): List<String> {
        val offered = choices.of(question, node)
        return when {
            question.type != QuestionType.RANK -> given.filter { it in offered }
            given.toSet() == offered.values.toSet() -> given
            else -> emptyList()
        }
    }

    private companion object {
        /** Lists that follow each other without end stop here. */
        const val MOST_IN_A_ROW = 20
        const val MOST_LOSSES = 2
    }
}

/** A question whose answers come from a list, and the fields on which it depends what is in the list. */
private class ListWatcher(val question: QuestionItem) {
    val ref: TreeReference = Places.refOf(question.ref)
    private val source = question.choices as? ChoiceSource.Listed

    /** With what they stand in: those who belong to a household that refuses leave the list of its people. */
    private val list = source?.watched.orEmpty().flatMapTo(hashSetOf()) { withParents(Places.generic(it)) }
    private val fields = list + withParents(question.ref)

    /** What is chosen by one person can be chosen by each of the others, and changes for all of them. */
    private val isShared = source != null && (source.isFromRecord || source.seesOtherEntries)

    private fun withParents(place: String): List<String> =
        generateSequence(place) { it.substringBeforeLast('/') }.takeWhile { it.isNotEmpty() }.toList()

    fun lists(place: String): Boolean = source?.isFromRecord == true && list.any { it.startsWith(place) }

    /** Each list once, however many answers it follows from: a thousand entries can begin with one each. */
    fun placesAfter(changes: List<Change>): Set<TreeReference> {
        val places = LinkedHashSet<TreeReference>()
        for (change in changes) {
            for (field in fields) {
                if (field !in change.fields) continue
                if (change.reachesOthers || (isShared && field in list)) return setOf(ref)
                places.add(ref.contextualize(sharedWith(field, change)))
            }
        }
        return if (ref in places) setOf(ref) else places
    }

    /** An answer in an entry changes fields in the same entry, and what it changes outside counts for all entries. */
    private fun sharedWith(field: String, change: Change): TreeReference {
        val same = field.split('/').zip(change.place.split('/')).takeWhile { (one, other) -> one == other }.size
        return change.ref.getSubReference(maxOf(same - 2, 0))
    }
}
