// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Choice
import org.javarosa.core.model.instance.TreeElement
import org.javarosa.core.model.instance.TreeReference

/**
 * The entries or rows that are choices, by the value that each stands for, at one moment. With it a list need not be
 * gone through to know whether it has a value: only the rows with that value are held against its filter. A thousand
 * people who each name another would otherwise be a million questions to the filter.
 */
internal class RowsByValue(
    private val model: FormModel,
    /** All entries of the record at a place, by the values that this list has for them. */
    private val entriesAt: (ChoiceSource.Listed, TreeReference) -> Map<String, List<TreeElement>>,
    /** The same for the rows of a list of the form. */
    private val rowsOf: (ChoiceSource.Listed, TreeReference) -> Map<String, List<TreeElement>>
) {
    private val known = HashMap<String, Map<String, List<TreeElement>>>()
    private val asked = HashMap<ChoiceSource, Int>()

    /** The choices for the question at [at], or null when the list is better gone through. */
    fun of(source: ChoiceSource.Listed, at: TreeReference, load: () -> LoadedChoices): LoadedChoices? {
        if (source.way == null || isQuickAnyway(source)) return null
        val way = source.way.contextualize(at)
        val rows = if (source.isFromRecord) {
            val all = way.removePredicates()
            known.getOrPut("${source.value} ${all.toString(true)}") { entriesAt(source, all) }
        } else {
            rowsOf(source, at)
        }
        return OneByOne(load) { value -> rows[value].orEmpty().any { isOn(way, it, at) } }
    }

    /** A list of the form is kept for the next question that it is filtered for in the same way: see [ChoiceLists]. */
    private fun isQuickAnyway(source: ChoiceSource.Listed): Boolean {
        if (source.isFromRecord || source.seesOtherEntries) return false
        val times = (asked[source] ?: 0) + 1
        asked[source] = times
        return times <= A_FEW
    }

    /** Whether it applies, and the filters on the way let it through. */
    private fun isOn(way: TreeReference, row: TreeElement, at: TreeReference): Boolean {
        model.form.watch.deadline.startRule()
        if (!row.isRelevant) return false
        val place = row.ref
        val context = model.contextAt(at)
        return (0 until way.size()).all { level ->
            way.getPredicate(level).orEmpty().all { filter ->
                val there = context.rescope(place.getSubReference(level), place.getMultiplicity(level))
                filter.eval(model.instance, there) == true
            }
        }
    }

    private companion object {
        /** For the answers of so few questions the rows are not put in order by their values. */
        const val A_FEW = 8
    }
}

/** Choices that are loaded only when somebody wants to have them all. */
private class OneByOne(load: () -> LoadedChoices, private val has: (String) -> Boolean) : LoadedChoices {
    private val all by lazy(LazyThreadSafetyMode.NONE, load)
    override val values: List<String> get() = all.values

    override fun contains(value: String): Boolean = try {
        has(value)
    } catch (e: RuntimeException) {
        // The whole list says what is wrong with its filter.
        if (e.isTooSlow) throw e
        value in all.values
    }

    override fun choices(language: String, at: TreeReference): List<Choice> = all.choices(language, at)

    override fun choice(value: String, at: TreeReference): Choice? = all.choice(value, at)
}
