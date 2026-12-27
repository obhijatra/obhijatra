// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Choice
import org.javarosa.core.model.instance.TreeElement
import org.javarosa.core.model.instance.TreeReference

/**
 * The entries that are choices, by the value that each stands for, at one moment. With it a list need not be gone
 * through to know whether it has a value: only the entries with that value are held against its filter. A thousand
 * people who each name another would otherwise be a million questions to the filter.
 */
internal class EntriesByValue(private val model: FormModel, private val cell: (TreeElement, String) -> String) {
    private val known = HashMap<String, Map<String, List<TreeElement>>>()

    /** The choices for the question at [at], or null when the list has to be gone through to know any of them. */
    fun of(source: ChoiceSource.Listed, at: TreeReference, load: () -> LoadedChoices): LoadedChoices? {
        val way = source.way?.contextualize(at) ?: return null
        val all = way.removePredicates()
        val byValue = known.getOrPut("${source.value} ${all.toString(true)}") {
            model.nodesAt(all).groupBy { cell(it, source.value) } - ""
        }
        return OneByOne(load) { value -> byValue[value].orEmpty().any { isOn(way, it, at) } }
    }

    /** Whether the filters on the way let this entry through, and it applies. */
    private fun isOn(way: TreeReference, entry: TreeElement, at: TreeReference): Boolean {
        val place = entry.ref
        val toIt = way.clone()
        for (level in 0 until place.size()) toIt.setMultiplicity(level, place.getMultiplicity(level))
        return entry.isRelevant && model.contextAt(at).expandReference(toIt).isNotEmpty()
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
