// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Choice
import io.github.obhijatra.app.engine.api.Media
import io.github.obhijatra.app.engine.api.Text
import org.javarosa.core.model.condition.EvaluationContext
import org.javarosa.core.model.instance.AbstractTreeElement
import org.javarosa.core.model.instance.TreeElement
import org.javarosa.core.model.instance.TreeReference
import org.javarosa.xform.parse.RandomizeHelper
import org.javarosa.xpath.XPathNodeset
import org.javarosa.xpath.expr.XPathExpression

/** The choices of a question as they are now. */
internal interface LoadedChoices {
    val values: List<String>

    operator fun contains(value: String): Boolean

    /** For the question at [at], because the words of a choice can show an answer: "Child of Mina". */
    fun choices(language: String, at: TreeReference): List<Choice>

    /** The first one with this value. */
    fun choice(value: String, at: TreeReference): Choice?

    companion object {
        val NONE: LoadedChoices = ListedChoices(
            emptyList(),
            object : ChoiceWords {
                override fun choice(place: Int, at: TreeReference) = error("There are no choices.")

                override fun showAnswers(place: Int) = false
            }
        )
    }
}

/** Says the choices of a list in the language that is in use, each by its place in the list. */
internal interface ChoiceWords {
    fun choice(place: Int, at: TreeReference): Choice

    fun showAnswers(place: Int): Boolean
}

internal class ListedChoices(override val values: List<String>, private val words: ChoiceWords) : LoadedChoices {
    private val set: Set<String> by lazy(LazyThreadSafetyMode.NONE) { values.toHashSet() }
    private var language: String? = null
    private var choices: List<Choice> = emptyList()

    /** Those that show answers. They can be others at any moment, and are others in every entry of a repeat. */
    private var changing: List<Int> = emptyList()

    override fun contains(value: String): Boolean = value in set

    override fun choices(language: String, at: TreeReference): List<Choice> {
        if (this.language != language) {
            choices = values.indices.map { words.choice(it, at) }
            changing = values.indices.filter(words::showAnswers)
            this.language = language
        } else if (changing.isNotEmpty()) {
            choices = choices.toMutableList().also { for (place in changing) it[place] = words.choice(place, at) }
        }
        return choices
    }

    override fun choice(value: String, at: TreeReference): Choice? =
        values.indexOf(value).takeIf { it >= 0 }?.let { words.choice(it, at) }
}

/** Finds the choices of the questions of a session. A long list is gone through once for each answer that filters it. */
internal class ChoiceLists(private val model: FormModel, private val wordings: Wordings, private val chance: Long) {
    private class Kept(val key: List<Any>, val choices: LoadedChoices)

    private val kept = HashMap<ChoiceSource, ArrayDeque<Kept>>()

    /** A list without its filters, by the values of its rows. */
    private class Whole(val rows: Map<String, List<TreeElement>>) {
        val hasRepeats: Boolean = rows.any { it.value.size > 1 }
    }

    /** Those of the form that were searched so. */
    private val whole = HashMap<ChoiceSource, Whole>()
    private var rows: RowsByValue? = null

    fun of(question: QuestionItem, at: TreeReference): LoadedChoices = of(question.choices, at)

    private fun of(source: ChoiceSource?, at: TreeReference): LoadedChoices = when (source) {
        null -> LoadedChoices.NONE
        is ChoiceSource.Written -> keep(source, emptyList()) { written(source) }
        is ChoiceSource.Listed -> rows?.of(source, at) { goneThrough(source, at) } ?: goneThrough(source, at)
    }

    /** Entries of the record change with every answer. */
    private fun goneThrough(source: ChoiceSource.Listed, at: TreeReference): LoadedChoices =
        if (source.isFromRecord) listed(source, at) else keep(source, keyOf(source, at)) { listed(source, at) }

    /**
     * For looking at many lists at one moment, such as whom each of a thousand people has named: then it is asked for
     * each name alone whether a list has it.
     */
    fun <T> whileNothingChanges(look: () -> T): T {
        rows = RowsByValue(model, { source, all -> byValue(source, model.nodesAt(all)) }) { source, at ->
            wholeOf(source, at).rows
        }
        try {
            return look()
        } finally {
            rows = null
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

    /** The answers that the filter of the list looks at, and from where when it looks at those in other entries. */
    private fun keyOf(source: ChoiceSource.Listed, at: TreeReference): List<Any> {
        val from = if (source.seesOtherEntries) TreeReference.rootRef() else at
        val answers = source.watched.map { ref ->
            model.nodesAt(ref, from).map { if (it.isRelevant) Values.written(it) else "" }
        }
        val place = if (source.seesOtherEntries) listOf(at.toString(true)) else emptyList()
        return answers + place + if (source.order == null) emptyList() else listOf(seedOf(source.order, at))
    }

    /** The answers that narrow the list of this question down now, of those that apply or of all. */
    fun narrowing(question: QuestionItem, at: TreeReference, alsoHidden: Boolean = false) = Narrowing(
        (question.choices as? ChoiceSource.Listed)?.narrowedBy.orEmpty().map { ref ->
            model.nodesAt(ref, at)
                .filter { alsoHidden || it.isRelevant }
                .map(Values::written)
                .filter(String::isNotEmpty)
        }
    )

    private fun written(source: ChoiceSource.Written) = ListedChoices(
        source.items.map { it.value },
        object : ChoiceWords {
            override fun choice(place: Int, at: TreeReference): Choice {
                val item = source.items[place]
                val label = wordings.text(item.label, at) ?: Text.of(item.value)
                return Choice(item.value, label, wordings.media(item.label), emptyMap())
            }

            override fun showAnswers(place: Int): Boolean = wordings.showsAnswers(source.items[place].label)
        }
    )

    private fun listed(source: ChoiceSource.Listed, at: TreeReference): LoadedChoices {
        val found = rowsOf(source, source.nodes, at).filter { cell(it, source.value).isNotEmpty() }
        val rows = if (source.order == null) found else RandomizeHelper.shuffle(found, seedOf(source.order, at))
        return ListedChoices(
            rows.map { cell(it, source.value) },
            object : ChoiceWords {
                override fun choice(place: Int, at: TreeReference): Choice = choiceOf(source, rows[place], at)

                override fun showAnswers(place: Int): Boolean =
                    source.isTextId && wordings.showsAnswers(labelIn(source, rows[place]))
            }
        )
    }

    private fun choiceOf(source: ChoiceSource.Listed, row: TreeElement, at: TreeReference): Choice {
        val value = cell(row, source.value)
        val label = labelIn(source, row)
        val media = if (source.isTextId) wordings.media(label) else Media.NONE
        return Choice(value, wordsOf(label, source.isTextId, at) ?: Text.of(value), media, propertiesOf(row))
    }

    private fun labelIn(source: ChoiceSource.Listed, row: TreeElement): String =
        source.label?.let { cell(row, it) }.orEmpty()

    /**
     * A choice that the list of this question does not offer: with its words if a row still has them, and otherwise with
     * its code.
     */
    fun gone(question: QuestionItem, value: String, at: TreeReference): Choice {
        val source = question.choices as? ChoiceSource.Listed
        val choice = source?.let { inWhole(it, value, at) } ?: Choice(value, Text.of(value), Media.NONE, emptyMap())
        return choice.copy(isGone = true)
    }

    /** Where every village counts its houses from 1, a value alone does not say which house is meant. */
    private fun inWhole(source: ChoiceSource.Listed, value: String, at: TreeReference): Choice? {
        val all = wholeOf(source, at)
        if (all.hasRepeats && source.certain != null) return of(source.certain, at).choice(value, at)
        return all.rows[value]?.let { choiceOf(source, it.first(), at) }
    }

    private fun wholeOf(source: ChoiceSource.Listed, at: TreeReference): Whole {
        fun load() = Whole(byValue(source, rowsOf(source, source.allNodes, at)))
        return if (source.isFromRecord) load() else whole.getOrPut(source, ::load)
    }

    private fun byValue(source: ChoiceSource.Listed, rows: List<TreeElement>): Map<String, List<TreeElement>> {
        val found = LinkedHashMap<String, MutableList<TreeElement>>()
        // Hardly any value is there twice, and the lists for twenty thousand of them must stay small.
        for (row in rows) found.getOrPut(cell(row, source.value)) { ArrayList(1) }.add(row)
        found.remove("")
        return found
    }

    private fun wordsOf(label: String, isTextId: Boolean, at: TreeReference): Text? = when {
        label.isEmpty() -> null
        isTextId -> wordings.translated(label, at)
        else -> Markdown.text(listOf(Markdown.Part(label, isValue = false))).takeIf { it.nodes.isNotEmpty() }
    }

    private fun rowsOf(source: ChoiceSource.Listed, nodes: XPathExpression, at: TreeReference): List<TreeElement> {
        val watch = model.form.watch
        val context: EvaluationContext = model.contextAt(at)
        return try {
            watch.deadline.startRule()
            val found = nodes.eval(model.instance, context) as? XPathNodeset
            watch.errors.clear { "choices $at" }
            found?.references.orEmpty().mapNotNull { ref ->
                val node: AbstractTreeElement<*>? = context.resolveReference(ref)
                node as? TreeElement
            }
        } catch (e: RuntimeException) {
            if (e.isTooSlow) throw RuleTooSlow()
            watch.errors.put("choices $at", at, e)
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
        return node?.let(Values::inRules).orEmpty()
    }

    private fun propertiesOf(row: TreeElement): Map<String, String> {
        if (row is RowElement) return row.table.rowAt(row.row)
        return Entries.childrenOf(row).filter { it.isLeaf }.associate { it.name to Values.inRules(it) }
    }

    private companion object {
        /** A person goes back and forth between a few answers. */
        const val MOST_KEPT = 8
    }
}
