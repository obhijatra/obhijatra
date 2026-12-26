// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.javarosa.OfferedChoices.Companion.heldIn
import io.github.obhijatra.app.engine.javarosa.OfferedChoices.Companion.isFromList
import org.javarosa.core.model.QuickTriggerable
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

    /** A question whose answers come from a list, and the fields on which it depends what is in the list. */
    private class Watcher(val question: QuestionItem, val fields: Set<String>)

    private val form = model.form
    private val reach = HashMap<String, Reach>()
    private val watchers = form.layout.all().filterIsInstance<QuestionItem>().mapNotNull(::watcherOf).toList()
    private var depth = 0

    /** Rises when a page may have come or gone. */
    var layoutChanges = 0
        private set

    fun changeLayout() {
        layoutChanges++
    }

    fun write(node: TreeElement, text: String) {
        if (Values.written(node) == text || depth > MOST_IN_A_ROW) return
        val place = Places.generic(node.ref)
        node.setAnswer(Values.read(text, form.fields[place]?.code ?: RuleReader.dataType("")))
        depth++
        try {
            val worked = workOut(node.ref, place)
            if (worked.any { (it.triggerable.expr as? GuardedRule)?.kind == RuleKind.RELEVANT }) changeLayout()
            for (action in form.actions) {
                if (action.question == place && Moment.VALUE_CHANGED in action.moments) carryOut(action, node.ref)
            }
            val changed = worked.flatMapTo(hashSetOf(place)) { rule -> rule.triggerable.targets.map(Places::generic) }
            val from = if (reach[place] == Reach.EVERY_ENTRY) TreeReference.rootRef() else node.ref
            for (watcher in watchers) if (watcher.fields.any { it in changed }) dropMissing(watcher.question, from)
        } finally {
            depth--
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
        Values.written(model.value(rule, target.ref), target.dataType)

    // ---- Answers that are no longer in the list ----

    /** Answers from a draft or a finished record: they stay, even where the list has lost the choice since. */
    fun takeIn(below: List<TreeElement>, work: () -> Unit) = choices.arriving(below, work)

    private fun watcherOf(question: QuestionItem): Watcher? {
        val source = question.choices as? ChoiceSource.Listed ?: return null
        val around = generateSequence(question.ref) { it.substringBeforeLast('/') }.takeWhile { it.isNotEmpty() }
        return Watcher(question, (source.watched.map(Places::generic) + around).toSet())
    }

    /** After everything was worked out again. */
    fun dropAllMissing() {
        for (question in form.layout.all()) {
            if (question is QuestionItem) dropMissing(question, TreeReference.rootRef())
        }
    }

    /** Takes answers out that the list no longer has: a village, after another district was chosen. */
    private fun dropMissing(question: QuestionItem, from: TreeReference) {
        if (!question.isFromList) return
        for (node in model.nodesAt(Places.refOf(question.ref), from)) {
            val values = heldIn(question, node)
            if (values.isEmpty() || !node.isRelevant) continue
            val offered = choices.of(question, node)
            if (values.any { it !in offered }) write(node, values.filter { it in offered }.joinToString(" "))
        }
    }

    private companion object {
        /** Actions that set each other off without end stop here. */
        const val MOST_IN_A_ROW = 20
    }
}
