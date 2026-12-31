// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.FormErrorCode
import io.github.obhijatra.app.engine.api.FormException
import io.github.obhijatra.app.engine.api.Removal
import org.javarosa.core.model.instance.TreeElement

/** An entry that a person took out, and where it was. */
internal class TakenOut(val repeat: LiveRepeat, val entry: LiveEntry, val index: Int) : Removal

/** Adds entries to repeats and takes them out, also by the answer that says how many there are. */
internal class RepeatEntries(
    private val model: FormModel,
    private val tree: LiveTree,
    private val changes: RecordChanges,
    private val choices: OfferedChoices,
    private val start: RecordStart
) {
    private val hasNeighbours = model.form.rules.any { it.rule.seesOtherEntries }

    /** What is in the entries of each repeat and counts outside of them: an area that is part of a total. */
    private val seenOutside: Map<String, Set<String>> by lazy(LazyThreadSafetyMode.NONE) {
        model.form.repeats.associateWith { repeat ->
            model.form.rules.filterNot { it.ref.startsWith("$repeat/") }
                .flatMap { it.rule.getTriggers(Places.refOf(it.ref)).map(Places::generic) }
                .filterTo(LinkedHashSet()) { it.startsWith("$repeat/") }
        }
    }

    /** Counted repeats and what contains them, so that a form without any costs nothing. */
    private val counted = HashSet<LayoutItem>()

    init {
        for (item in model.form.layout) collectCounted(item)
    }

    private fun collectCounted(item: LayoutItem): Boolean {
        val isInside = item.children.map(::collectCounted).any { it }
        val isCounted = isInside || (item as? RepeatItem)?.count != null
        if (isCounted) counted.add(item)
        return isCounted
    }

    /** Adds an empty entry at this place, counted from 0. */
    fun add(repeat: LiveRepeat, index: Int): LiveEntry {
        mustHaveRoom(repeat)
        val element = model.addLast(repeat.container, repeat.item.ref)
        val entry = tree.entryFor(repeat, element)
        repeat.entries.add(index, entry)
        if (index < repeat.entries.lastIndex) arrange(repeat) else followEntries(repeat)
        start.openEntries(repeat.item.ref, listOf(element))
        changes.dropAllMissing()
        changes.changeLayout()
        return entry
    }

    private fun mustHaveRoom(repeat: LiveRepeat) {
        val most = when {
            repeat.entries.size >= Entries.MOST -> Entries.MOST
            roomFor(repeat) <= 0 -> Entries.MOST_IN_ALL
            else -> return
        }
        val details = mapOf("field" to repeat.item.field, "most" to most.toString())
        throw FormException(FormErrorCode.REPEAT_FULL, details)
    }

    /** How many more there can be, each with the entries that a new one has within it. */
    private fun roomFor(repeat: LiveRepeat): Int {
        val within = Entries.templateOf(repeat.container, repeat.item.name)?.let(Entries::countIn) ?: 0
        return maxOf(Entries.MOST_IN_ALL - Entries.countIn(model.root), 0) / (within + 1)
    }

    fun takeOut(entry: LiveEntry): TakenOut {
        val repeat = entry.repeat
        val index = repeat.entries.indexOf(entry)
        choices.leaving(listOf(entry.element))
        model.remove(repeat.item.ref, entry.element)
        repeat.entries.removeAt(index)
        entry.isTakenOut = true
        followEntries(repeat)
        changes.changeLayout()
        changes.dropAllMissing()
        return TakenOut(repeat, entry, index)
    }

    fun putBack(removal: TakenOut) {
        mustHaveRoom(removal.repeat)
        comeBack(removal.entry)
        removal.repeat.entries.add(minOf(removal.index, removal.repeat.entries.size), removal.entry)
        choices.arriving(listOf(removal.entry.element)) { arrange(removal.repeat) }
        changes.changeLayout()
        changes.dropAllMissing()
    }

    /** The entry that the repeat stands in can have another place by now, and all that is in this one with it. */
    private fun comeBack(entry: LiveEntry) {
        entry.isTakenOut = false
        entry.element.clearChildrenCaches()
    }

    private fun arrange(repeat: LiveRepeat) {
        Entries.arrange(repeat.container, repeat.item.name, repeat.entries.map { it.element })
        changes.workOutAllAgain()
    }

    /**
     * When an entry comes or goes, the engine does not work out rules again that look at another entry than their own.
     * It also leaves out totals of what is in a group or a repeat of the entry, and works out an average before the
     * total that it is made of.
     */
    private fun followEntries(repeat: LiveRepeat) {
        if (hasNeighbours) changes.workOutAllAgain() else changes.workOutFrom(seenOutside.getValue(repeat.item.ref))
    }

    // ---- Repeats whose number of entries follows an answer ----

    /**
     * Entries bring questions that other counts can follow, so this goes on until nothing changes. While [isDoubtful],
     * a number that breaks its own rule, more than a few entries have to wait: 200 people in a household is a slip.
     */
    fun followCounts(isDoubtful: () -> Boolean) {
        if (counted.isEmpty()) return
        for (round in 0 until MOST_ROUNDS) if (!followCounts(tree.nodes, isDoubtful)) return
    }

    private fun followCounts(nodes: List<LiveNode>, isDoubtful: () -> Boolean): Boolean {
        var hasChanged = false
        for (node in nodes) {
            if (node !is LiveEntry && node.item !in counted) continue
            if (node is LiveRepeat && node.item.count != null) hasChanged = follow(node, isDoubtful) || hasChanged
            hasChanged = followCounts(node.children.toList(), isDoubtful) || hasChanged
        }
        return hasChanged
    }

    private fun follow(repeat: LiveRepeat, isDoubtful: () -> Boolean): Boolean {
        val count = repeat.item.count
        if (count == null || !repeat.isRelevant) return false
        val asked = count.asked(model.value(count.rule, repeat.ref)) ?: return false
        val wanted = asked.coerceIn(0, Entries.MOST)
        val lacking = wanted - repeat.entries.size
        val more = if (lacking > 0) minOf(lacking, roomFor(repeat)) else lacking
        if (more == 0 || (more > FEW && isDoubtful())) return false
        if (more < 0) shorten(repeat, wanted) else lengthen(repeat, more)
        changes.changeLayout()
        return true
    }

    private fun shorten(repeat: LiveRepeat, wanted: Int) {
        val last = repeat.entries.subList(wanted, repeat.entries.size)
        choices.leaving(last.map { it.element })
        last.forEach { it.isTakenOut = true }
        repeat.aside = last + repeat.aside
        last.clear()
        arrange(repeat)
        changes.dropAllMissing()
    }

    private fun lengthen(repeat: LiveRepeat, more: Int) {
        val back = repeat.aside.take(more)
        if (back.isNotEmpty()) bringBack(repeat, back)
        if (back.size < more) addNew(repeat, more - back.size)
    }

    /** Entries that were there before come back with their answers. */
    private fun bringBack(repeat: LiveRepeat, back: List<LiveEntry>) {
        repeat.aside = repeat.aside.drop(back.size)
        back.forEach(::comeBack)
        repeat.entries.addAll(back)
        choices.arriving(back.map { it.element }) { arrange(repeat) }
        changes.dropAllMissing()
    }

    private fun addNew(repeat: LiveRepeat, number: Int) {
        val new = List(number) { newEntry(repeat, repeat.entries.size + it) }
        new.mapTo(repeat.entries) { tree.entryFor(repeat, it) }
        arrange(repeat)
        start.openEntries(repeat.item.ref, new)
        changes.dropAllMissing()
    }

    /** All that is set aside at this moment, also within other entries that are. */
    fun aside(): EntriesAside = EntriesAside().also {
        collectAside(tree.nodes, it)
        it.narrowed.putAll(choices.narrowed)
    }

    private fun collectAside(nodes: List<LiveNode>, into: EntriesAside) {
        for (node in nodes) {
            if (node !is LiveEntry && node.item !in counted) continue
            if (node is LiveRepeat) {
                into.put(node.container, node.item.name, node.aside.map { it.element })
                collectAside(node.aside, into)
            }
            collectAside(node.children, into)
        }
    }

    private fun newEntry(repeat: LiveRepeat, index: Int): TreeElement =
        Entries.copyOf(checkNotNull(Entries.templateOf(repeat.container, repeat.item.name)), index)

    private companion object {
        /** Up to this many entries are made at once whatever the answer they come from. */
        const val FEW = 20
        const val MOST_ROUNDS = 10
    }
}
