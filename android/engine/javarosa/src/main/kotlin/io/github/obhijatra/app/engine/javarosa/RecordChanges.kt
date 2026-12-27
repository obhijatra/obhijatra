// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.QuestionType
import io.github.obhijatra.app.engine.javarosa.OfferedChoices.Companion.heldIn
import io.github.obhijatra.app.engine.javarosa.OfferedChoices.Companion.isFromList
import org.javarosa.core.model.QuickTriggerable
import org.javarosa.core.model.data.IAnswerData
import org.javarosa.core.model.instance.TreeElement
import org.javarosa.core.model.instance.TreeReference

/** Writes into the record, and lets everything follow that depends on it. */
internal class RecordChanges(
    private val model: FormModel,
    private val choices: OfferedChoices,
    /** The form wants the place in this field. */
    private val askForPlace: (TreeElement) -> Unit
) {
    /** The rules for a field in one entry can look at other entries, or at a total that others look at again. */
    private enum class Reach { OWN_ENTRY, EVERY_ENTRY }

    /** A question whose answers come from a list, and the fields on which it depends what is in the [list]. */
    private class Watcher(val question: QuestionItem, val list: Set<String>, around: List<String>) {
        val fields = list + around
        val ref = Places.refOf(question.ref)
        val ranksEntries =
            question.type == QuestionType.RANK && (question.choices as ChoiceSource.Listed).isFromRecord
    }

    /** What was written because lists had lost what answers held: an answer that is gone, and what followed from it. */
    class Lost(val node: TreeElement, val before: String, val after: String)

    /** A new answer, and with it the fields that were worked out because of it. */
    private class Change(val ref: TreeReference, val place: String, val fields: Set<String>)

    private val form = model.form
    private val beginning = Beginning(model)

    /** While a record or an entry begins: what has been written so far. */
    private var first: MutableList<Change>? = null
    private val reach = HashMap<String, Reach>()
    private val watchers = form.layout.all().filterIsInstance<QuestionItem>().mapNotNull(::watcherOf).toList()
    private var depth = 0
    private var lost: MutableList<Lost>? = null

    /** Rises when a page may have come or gone. */
    var layoutChanges = 0
        private set

    fun changeLayout() {
        layoutChanges++
    }

    fun write(node: TreeElement, text: String) = write(node, text, setsOff = true)

    /** For what the device puts in by itself: it is no answer that sets anything off. */
    fun putIn(node: TreeElement, text: String) = write(node, Xml.clean(text), setsOff = false)

    private fun write(node: TreeElement, text: String, setsOff: Boolean) {
        val place = Places.generic(node.ref)
        val type = form.fields[place]?.code ?: RuleReader.dataType("")
        val data: IAnswerData? = Values.read(text, type)
        val before = Values.written(node)
        val after = Values.inField(data, type)
        if (before == after || depth > MOST_IN_A_ROW) return
        lost?.add(Lost(node, before, after))
        node.setAnswer(data)
        depth++
        try {
            val worked = workOut(node.ref, place)
            if (worked.any { (it.triggerable.expr as? GuardedRule)?.kind == RuleKind.RELEVANT }) changeLayout()
            if (setsOff) {
                for (action in form.actions) {
                    if (action.question == place && Moment.VALUE_CHANGED in action.moments) carryOut(action, node.ref)
                }
            }
            val change = Change(node.ref, place, changedBy(worked, place))
            first?.add(change) ?: dropMissing(listOf(change))
        } finally {
            depth--
        }
    }

    private fun changedBy(worked: Collection<QuickTriggerable>, place: String): Set<String> =
        worked.flatMapTo(hashSetOf(place)) { rule -> rule.triggerable.targets.map(Places::generic) }

    /** Lets the form write first answers into the record or these new entries, and all else follow: see [Beginning]. */
    fun begin(parts: List<TreeElement>, work: () -> Unit) {
        val written = ArrayList<Change>()
        first = written
        val wasHidden = try {
            beginning.withNothingHidden(parts, work)
        } finally {
            first = null
        }
        if (wasHidden && written.size > A_FEW) {
            workOutAllAgain()
            return dropAllMissing()
        }
        dropMissing(if (wasHidden) written.map(::workedOutAgain) else written)
    }

    private fun workedOutAgain(change: Change) =
        Change(change.ref, change.place, changedBy(workOut(change.ref, change.place), change.place))

    /** What came by chance or from the clock stays as it is. */
    fun workOutAllAgain() {
        val watch = form.watch
        watch.keeping = Keeping.CHANCE_AND_TIME
        try {
            model.workOutAll()
        } finally {
            watch.keeping = Keeping.NOTHING
        }
    }

    private fun workOut(ref: TreeReference, place: String): Collection<QuickTriggerable> {
        val generic = ref.genericize()
        if (reach[place] == Reach.EVERY_ENTRY) return model.workOut(generic)
        val worked = model.workOut(ref)
        if (place !in reach) reach[place] = if (reachesOthers(place, worked)) Reach.EVERY_ENTRY else Reach.OWN_ENTRY
        return if (reach[place] == Reach.EVERY_ENTRY) model.workOut(generic) else worked
    }

    /**
     * The engine works out rules inside a repeat for the changed entry only. That is not enough when a rule looks at
     * other entries, or when a rule outside the repeat, such as a total, is used inside it again.
     */
    private fun reachesOthers(place: String, worked: Collection<QuickTriggerable>): Boolean =
        form.repeats.filter { place.startsWith("$it/") }.any { repeat ->
            fun isInside(rule: QuickTriggerable) = "${Places.generic(rule.context)}/".startsWith("$repeat/")
            val (inside, outside) = worked.partition(::isInside)
            inside.any { (it.triggerable.expr as? GuardedRule)?.seesOtherEntries == true } ||
                outside.any { rule -> rule.triggerable.immediateCascades.any(::isInside) }
        }

    // ---- What the form writes by itself ----

    fun carryOut(moment: Moment, within: TreeReference = TreeReference.rootRef()) {
        for (action in form.actions) if (moment in action.moments) carryOut(action, within)
    }

    fun carryOut(action: FormAction, within: TreeReference) {
        for (target in model.nodesAt(Places.refOf(action.ref), within)) {
            when {
                action.takesPlace -> askForPlace(target)
                action.rule == null -> write(target, Xml.clean(action.text))
                else -> write(target, valueOf(action.rule, target))
            }
        }
    }

    private fun valueOf(rule: GuardedRule, target: TreeElement): String =
        Xml.clean(Values.written(model.value(rule, target.ref), target.dataType))

    // ---- Answers that are no longer in the list ----

    private fun watcherOf(question: QuestionItem): Watcher? {
        val source = question.choices as? ChoiceSource.Listed ?: return null
        val watched = source.watched.map(Places::generic)
        // Those who belong to a household that refuses leave the list of its people, and the ranking of them is no more.
        val hiding = if (question.type == QuestionType.RANK) watched.flatMap(::withParents) else watched
        return Watcher(question, hiding.toSet(), withParents(question.ref))
    }

    private fun withParents(place: String): List<String> =
        generateSequence(place) { it.substringBeforeLast('/') }.takeWhile { it.isNotEmpty() }.toList()

    /** After everything was worked out again. */
    fun dropAllMissing() {
        for (question in form.layout.all()) {
            if (question is QuestionItem) dropMissing(question, Places.refOf(question.ref))
        }
    }

    /** New entries are choices at once when the form itself gives them their values: a ranking then lacks them. */
    fun entriesCame(repeat: String) {
        for (watcher in watchers) {
            if (watcher.ranksEntries && watcher.fields.any { it.startsWith("$repeat/") }) {
                dropMissing(watcher.question, watcher.ref)
            }
        }
    }

    /** Looks at each list once, however many answers it follows from: a thousand entries can begin with one each. */
    private fun dropMissing(changes: List<Change>) {
        for (watcher in watchers) {
            val places = changes.filter { change -> watcher.fields.any { it in change.fields } }
                .mapTo(LinkedHashSet()) { placeAfter(it, watcher) }
            val fewest = if (watcher.ref in places) setOf(watcher.ref) else places
            fewest.forEach { dropMissing(watcher.question, it) }
        }
    }

    private fun placeAfter(change: Change, watcher: Watcher): TreeReference {
        // Who is ranked by one person of a household can be ranked by each of the others.
        val ranksIt = watcher.ranksEntries && watcher.list.any { it in change.fields }
        val isAnywhere = ranksIt || reach[change.place] == Reach.EVERY_ENTRY
        return if (isAnywhere) watcher.ref else watcher.ref.contextualize(change.ref)
    }

    /**
     * Takes answers out that the list no longer has: a village, after another district was chosen. A ranking is about
     * all choices of its list. When one has left it or joined it, what is left would be an order that nobody gave, so
     * the question is asked again.
     */
    private fun dropMissing(question: QuestionItem, place: TreeReference) {
        if (!question.isFromList) return
        for (node in model.nodesAt(place)) {
            val values = heldIn(question, node)
            if (values.isEmpty() || !node.isRelevant) continue
            val offered = choices.of(question, node)
            val right = when {
                question.type != QuestionType.RANK -> values.filter { it in offered }
                values.toSet() == offered.values.toSet() -> values
                else -> emptyList()
            }
            if (right.size < values.size) write(node, right.joinToString(" "))
            choices.noteNarrowing(question, node)
        }
    }

    /** The same, and gives what was lost by it, for the case that a person takes back what was the cause. */
    fun dropAllMissingAndTell(): List<Lost> {
        val found = ArrayList<Lost>()
        lost = found
        try {
            dropAllMissing()
        } finally {
            lost = null
        }
        return found
    }

    /**
     * Brings back what a person has not answered anew since, the last loss first, because one can have led to another.
     * No list is looked at before all of it is back, so [dropAllMissing] has to follow.
     */
    fun bringBack(answers: List<Lost>) {
        first = ArrayList()
        try {
            for (it in answers.asReversed()) {
                val isInRecord = model.nodeAt(it.node.ref) === it.node
                if (isInRecord && Values.written(it.node) == it.after) write(it.node, it.before, setsOff = false)
            }
        } finally {
            first = null
        }
    }

    private companion object {
        /** Actions that set each other off without end stop here. */
        const val MOST_IN_A_ROW = 20

        /** For more first answers than this it is quicker to work out the whole form than what follows each. */
        const val A_FEW = 20
    }
}
