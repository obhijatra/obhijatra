// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.CalculationError
import io.github.obhijatra.app.engine.api.Choice
import io.github.obhijatra.app.engine.api.Media
import io.github.obhijatra.app.engine.api.Text
import org.javarosa.core.model.condition.EvaluationContext
import org.javarosa.core.model.instance.AbstractTreeElement
import org.javarosa.core.model.instance.TreeElement
import org.javarosa.core.model.instance.TreeReference
import org.javarosa.xform.parse.RandomizeHelper
import org.javarosa.xpath.XPathNodeset

/** The choices of a question as they are now. */
internal class LoadedChoices(val values: List<String>, private val inLanguage: (String) -> List<Choice>) {
    val set: Set<String> by lazy(LazyThreadSafetyMode.NONE) { values.toHashSet() }
    private var language: String? = null
    private var choices: List<Choice> = emptyList()

    fun choices(language: String): List<Choice> {
        if (this.language != language) choices = inLanguage(language)
        this.language = language
        return choices
    }

    companion object {
        val NONE = LoadedChoices(emptyList()) { emptyList() }
    }
}

/** Finds the choices of the questions of a session. A long list is gone through once for each answer that filters it. */
internal class ChoiceLists(private val model: FormModel, private val wordings: Wordings, private val chance: Long) {
    private class Kept(val key: List<Any>, val choices: LoadedChoices)

    private val kept = HashMap<ChoiceSource, ArrayDeque<Kept>>()

    fun of(question: QuestionItem, at: TreeReference): LoadedChoices = when (val source = question.choices) {
        null -> LoadedChoices.NONE

        is ChoiceSource.Written -> keep(source, emptyList()) { written(source, at) }

        // Entries change with every answer, and there are few.
        is ChoiceSource.Listed -> if (source.isFromRecord) {
            listed(source, at)
        } else {
            keep(source, keyOf(source, at)) {
                listed(source, at)
            }
        }
    }

    private fun keep(source: ChoiceSource, key: List<Any>, load: () -> LoadedChoices): LoadedChoices {
        val known = kept.getOrPut(source, ::ArrayDeque)
        known.firstOrNull { it.key == key }?.let { return it.choices }
        val choices = load()
        if (known.size == MOST_KEPT) known.removeFirst()
        known.addLast(Kept(key, choices))
        return choices
    }

    /** The answers that the filter of the list looks at. */
    private fun keyOf(source: ChoiceSource.Listed, at: TreeReference): List<Any> {
        val answers = source.watched.map { ref ->
            model.nodesAt(ref, at).map { if (it.isRelevant) Values.written(it) else "" }
        }
        return if (source.order == null) answers else answers + seedOf(source.order, at)
    }

    private fun written(source: ChoiceSource.Written, at: TreeReference) =
        LoadedChoices(source.items.map { it.value }) {
            source.items.map {
                Choice(it.value, wordings.text(it.label, at) ?: Text.of(it.value), wordings.media(it.label), emptyMap())
            }
        }

    private fun listed(source: ChoiceSource.Listed, at: TreeReference): LoadedChoices {
        val found = rowsOf(source, at).filter { cell(it, source.value).isNotEmpty() }
        val rows = if (source.order == null) found else RandomizeHelper.shuffle(found, seedOf(source.order, at))
        return LoadedChoices(rows.map { cell(it, source.value) }) {
            rows.map { row ->
                val value = cell(row, source.value)
                val label = source.label?.let { cell(row, it) }.orEmpty()
                val media = if (source.isTextId) wordings.media(label) else Media.NONE
                Choice(value, wordsOf(label, source.isTextId, at) ?: Text.of(value), media, propertiesOf(row))
            }
        }
    }

    private fun wordsOf(label: String, isTextId: Boolean, at: TreeReference): Text? = when {
        label.isEmpty() -> null
        isTextId -> wordings.translated(label, at)
        else -> Markdown.text(listOf(Markdown.Part(label, isValue = false))).takeIf { it.nodes.isNotEmpty() }
    }

    private fun rowsOf(source: ChoiceSource.Listed, at: TreeReference): List<TreeElement> {
        val watch = model.form.watch
        val context: EvaluationContext = model.contextAt(at)
        return try {
            watch.deadline.startRule()
            val nodes = source.nodes.eval(model.instance, context) as? XPathNodeset
            nodes?.references.orEmpty().mapNotNull { ref ->
                val node: AbstractTreeElement<*>? = context.resolveReference(ref)
                node as? TreeElement
            }
        } catch (e: RuntimeException) {
            if (e.isTooSlow) throw RuleTooSlow()
            val path = watch.places.path(at)
            watch.errors.put("choices $path", CalculationError(path, e.message ?: e.javaClass.simpleName))
            emptyList()
        }
    }

    /** The same all the time that the record is open, or the choices would jump about on the screen. */
    private fun seedOf(order: ChoiceSource.Order, at: TreeReference): Long {
        val rule = order.seed ?: return chance xor model.form.watch.places.path(at).hashCode().toLong()
        return RandomizeHelper.toNumericWithLongHash(model.value(rule, at))
    }

    private fun cell(row: TreeElement, column: String): String {
        if (row is RowElement) return row.table.cell(row.row, column).orEmpty()
        var node: TreeElement? = row
        for (step in column.split('/')) {
            node = if (step.startsWith("@")) node?.getAttribute(null, step.substring(1)) else node?.getChild(step, 0)
        }
        return node?.let(Values::written).orEmpty()
    }

    private fun propertiesOf(row: TreeElement): Map<String, String> {
        if (row is RowElement) return row.table.rowAt(row.row)
        return Entries.childrenOf(row).filter { it.isLeaf }.associate { it.name to Values.written(it) }
    }

    private companion object {
        /** A person goes back and forth between a few answers. */
        const val MOST_KEPT = 8
    }
}
