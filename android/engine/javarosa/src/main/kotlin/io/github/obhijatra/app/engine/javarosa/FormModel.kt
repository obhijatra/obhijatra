// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.FormErrorCode
import io.github.obhijatra.app.engine.api.FormException
import org.javarosa.core.model.FormDef
import org.javarosa.core.model.FormIndex
import org.javarosa.core.model.QuickTriggerable
import org.javarosa.core.model.condition.ConditionAction
import org.javarosa.core.model.condition.EvaluationContext
import org.javarosa.core.model.condition.Triggerable
import org.javarosa.core.model.instance.FormInstance
import org.javarosa.core.model.instance.InstanceInitializationFactory
import org.javarosa.core.model.instance.TreeElement
import org.javarosa.core.model.instance.TreeReference
import org.kxml2.kdom.Element

/** A form in the form engine, with the rules of [form]. It holds one record at a time. */
internal class FormModel(
    val form: ParsedForm,
    /** For looking at a finished record: nothing in it is worked out again. */
    val isForViewing: Boolean,
    /** The record that `last-saved` refers to. */
    val lastSaved: Element?
) {
    private val def: FormDef = form.skeleton.toFormDef()
    private val empty: FormInstance

    init {
        Entries.complete(def.mainInstance.root, def.mainInstance.root)
        form.lists.forEach(def::addNonMainInstance)
        for (name in form.lastSavedLists) def.addNonMainInstance(lastSavedAs(name))
        ownFunctions(form.watch).forEach(def::addFunctionHandler)
        def.addFilterStrategy(WatchedFilter(form.watch.deadline))
        addRules()
        empty = def.mainInstance.clone()
    }

    val instance: FormInstance get() = def.mainInstance
    val root: TreeElement get() = def.mainInstance.root

    /** Forgets the record. */
    fun renew() = def.setInstance(empty.clone())

    /** The last record as a list of the form. Without one, and for what it does not have, every field is empty. */
    private fun lastSavedAs(name: String): FormInstance {
        val root: TreeElement = def.mainInstance.root.deepCopy(true)
        val instance = ListSources.instanceOf(name, root)
        clear(root)
        lastSaved?.let { RecordReader(instance, form.fields).read(it) }
        return instance
    }

    private fun clear(node: TreeElement) {
        if (node.isLeaf) node.setAnswer(null) else Entries.childrenOf(node).forEach(::clear)
    }

    private fun addRules() {
        for (bound in form.rules) {
            val ref = Places.refOf(bound.ref)
            val triggerable = triggerable(bound.rule, ref) ?: continue
            def.addTriggerable(triggerable).addTarget(ref)
        }
        try {
            def.finalizeTriggerables()
        } catch (e: IllegalStateException) {
            val fields = Cycles.fieldsIn(form).ifEmpty { throw e }.joinToString(", ")
            throw FormException(FormErrorCode.FORM_CYCLE, mapOf("fields" to fields), e)
        }
    }

    private fun triggerable(rule: GuardedRule, ref: TreeReference): Triggerable? {
        fun condition(yes: ConditionAction, no: ConditionAction) = Triggerable.condition(rule, yes, no, ref)
        return when (rule.kind) {
            RuleKind.CALCULATE -> if (isForViewing) null else Triggerable.recalculate(rule, ref)
            RuleKind.RELEVANT -> condition(ConditionAction.RELEVANT, ConditionAction.NOT_RELEVANT)
            RuleKind.REQUIRED -> condition(ConditionAction.REQUIRE, ConditionAction.DONT_REQUIRE)
            RuleKind.READONLY -> condition(ConditionAction.READ_ONLY, ConditionAction.ENABLE)
            RuleKind.CONSTRAINT, RuleKind.SHOWN -> null
        }
    }

    /** Works out every rule of the form. */
    fun workOutAll() = def.initialize(false, InstanceInitializationFactory())

    /** Works out what depends on the field at [ref], and gives the rules that were worked out. */
    fun workOut(ref: TreeReference): Collection<QuickTriggerable> = def.triggerTriggerables(ref)

    fun contextAt(ref: TreeReference): EvaluationContext = EvaluationContext(def.evaluationContext, ref)

    /** The value of a rule for the node at [at]. */
    fun value(rule: GuardedRule, at: TreeReference): Any = rule.evalRaw(instance, contextAt(at))

    /** Every node there is now at a place such as `/data/hh/name`, seen from [from]. */
    fun nodesAt(ref: TreeReference, from: TreeReference = TreeReference.rootRef()): List<TreeElement> =
        def.evaluationContext.expandReference(ref.contextualize(from)).mapNotNull(::nodeAt)

    fun nodeAt(ref: TreeReference): TreeElement? = instance.resolveReference(ref)

    /** Whether people could add entries here, were there none yet. */
    fun appliesWithoutEntries(repeat: TreeReference): Boolean = def.isRepeatRelevant(repeat)

    /** Adds an empty entry after the last one of the repeat, and works out what depends on it. */
    fun addLast(parent: TreeElement, repeat: String): TreeElement {
        val name = repeat.substringAfterLast('/')
        val position = parent.getChildMultiplicity(name)
        val ref = parent.ref.extendRef(name, position)
        def.createNewRepeat(indexOf(repeat, ref))
        val entry: TreeElement = checkNotNull(nodeAt(ref))
        Entries.complete(entry, checkNotNull(Entries.templateOf(parent, name)))
        return entry
    }

    fun remove(repeat: String, entry: TreeElement) {
        def.deleteRepeat(indexOf(repeat, entry.ref))
    }

    /** The engine names a place by the way through its repeats, with the number of the entry at each. */
    private fun indexOf(repeat: String, ref: TreeReference): FormIndex {
        var index: FormIndex? = null
        for ((path, place) in form.skeleton.wayTo(repeat).reversed()) {
            val level = Places.refOf(path)
            index = FormIndex(index, place, ref.getMultiplicity(level.size() - 1), level)
        }
        return checkNotNull(index)
    }
}
