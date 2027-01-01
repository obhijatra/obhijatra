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

    /** Who writes: an answer sets off what the form does then, and is all that counts from then on. */
    private enum class By { ANSWER, DEVICE, LIST }

    private val form = model.form
    private val beginning = Beginning(model)

    /** While much is written at once: what has been written so far. The lists are looked at when all of it is there. */
    private var written: MutableList<Change>? = null
    private val reach = HashMap<String, Reach>()
    private val answers = ListAnswers(model, choices)
    private val calculated = form.rules.filter { it.rule.kind == RuleKind.CALCULATE }.mapTo(HashSet()) { it.ref }
    private var depth = 0

    /** Rises when a page may have come or gone. */
    var layoutChanges = 0
        private set

    fun changeLayout() {
        layoutChanges++
    }

    fun write(node: TreeElement, text: String) = write(node, text, By.ANSWER)

    /** For what the device puts in by itself: it is no answer that sets anything off. */
    fun putIn(node: TreeElement, text: String) = write(node, Xml.clean(text), By.DEVICE)

    private fun write(node: TreeElement, text: String, by: By) {
        if (by != By.LIST) answers.forget(node)
        val place = Places.generic(node.ref)
        val type = form.fields[place]?.code ?: RuleReader.dataType("")
        val data: IAnswerData? = Values.read(text, type)
        if (Values.written(node) == Values.inField(data, type) || depth > MOST_IN_A_ROW) return
        node.setAnswer(data)
        depth++
        try {
            val change = changeAt(node.ref, place)
            written?.add(change) ?: followLists(listOf(change))
            if (by != By.ANSWER) return
            for (action in form.actions) {
                if (action.question == place && Moment.VALUE_CHANGED in action.moments) carryOut(action, node.ref)
            }
        } finally {
            depth--
        }
    }

    /** Works out what follows from the field at [ref]. */
    private fun changeAt(ref: TreeReference, place: String): Change {
        val worked = workOut(ref, place)
        if (worked.any { it.kind == RuleKind.RELEVANT }) changeLayout()
        val reachesOthers = reach[place] == Reach.EVERY_ENTRY
        val calculated = changedBy(worked.filter { it.kind == RuleKind.CALCULATE })
        answers.forgetWorkedOut(calculated, if (reachesOthers) TreeReference.rootRef() else ref)
        return Change(ref, place, changedBy(worked) + place, reachesOthers)
    }

    private val QuickTriggerable.kind: RuleKind? get() = (triggerable.expr as? GuardedRule)?.kind

    private fun changedBy(worked: Collection<QuickTriggerable>): Set<String> =
        worked.flatMapTo(hashSetOf()) { rule -> rule.triggerable.targets.map(Places::generic) }

    /** Lets the form write first answers into the record or these new entries, and all else follow: see [Beginning]. */
    fun begin(parts: List<TreeElement>, work: () -> Unit) {
        var wasHidden = false
        val changes = together { wasHidden = beginning.withNothingHidden(parts, work) }
        if (wasHidden && changes.size > A_FEW) {
            workOutAllAgain()
            return dropAllMissing()
        }
        followLists(if (wasHidden) changes.map { changeAt(it.ref, it.place) } else changes)
    }

    /** All that [work] writes. */
    private fun together(work: () -> Unit): List<Change> {
        val changes = ArrayList<Change>()
        written = changes
        try {
            work()
        } finally {
            written = null
        }
        return changes
    }

    /** What came by chance or from the clock stays as it is. */
    fun workOutAllAgain() {
        val watch = form.watch
        watch.keeping = Keeping.CHANCE_AND_TIME
        try {
            model.workOutAll()
        } finally {
            watch.keeping = Keeping.NOTHING
        }
        answers.forgetWorkedOut(calculated)
    }

    /** Works out what follows from these fields in all entries. The lists have to be looked at afterwards. */
    fun workOutFrom(places: Set<String>) {
        for (place in places) changeAt(Places.refOf(place), place)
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
        // A correction keeps the ID that it was given: see [RecordStart.correctionId].
        if (action.ref == form.instanceId && form.watch.host?.correctionId != null) return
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

    /**
     * Lets the words that the form has worked out follow [change], which sets another language. What a person has put in
     * their place stays.
     */
    fun sayAgain(change: () -> Unit) {
        val said = form.rules.filter { it.rule.givesWords }
            .flatMap { bound -> model.nodesAt(Places.refOf(bound.ref)).map { it to bound.rule } }
            .filter { (node, rule) -> Values.written(node) == valueOf(rule, node) }
        change()
        val again = said.map { (node, rule) -> Correction(node, valueOf(rule, node)) }
        followLists(correct(again.filter { it.text != Values.written(it.node) }))
    }

    // ---- Answers that are no longer in the list ----

    /** After everything was worked out again, or when entries have come or gone. */
    fun dropAllMissing() = followLists(null)

    private fun followLists(changes: List<Change>?) = answers.follow(changes, ::correct)

    /** Nobody has answered here: this sets nothing off. */
    private fun correct(corrections: List<Correction>): List<Change> {
        if (corrections.size <= A_FEW) return together { corrections.forEach { write(it.node, it.text, By.LIST) } }
        return corrections.groupBy { Places.generic(it.node.ref) }.map { (place, inEntries) ->
            for ((node, text) in inEntries) node.setAnswer(Values.read(text, form.fields[place]?.code ?: node.dataType))
            changeAt(inEntries.first().node.ref.genericize(), place)
        }
    }

    private companion object {
        /** Actions that set each other off without end stop here. */
        const val MOST_IN_A_ROW = 20

        /** For more answers at once than this it is quicker to work out what follows in all entries together. */
        const val A_FEW = 20
    }
}
