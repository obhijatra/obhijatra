// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import org.javarosa.core.model.instance.TreeReference
import org.javarosa.xpath.XPathConditional
import org.javarosa.xpath.expr.XPathExpression
import org.javarosa.xpath.expr.XPathPathExpr
import org.kxml2.kdom.Element

/** Where the choices of a question come from. */
internal sealed interface ChoiceSource {
    /** They are written in the form, one by one. */
    class Written(val items: List<Item>) : ChoiceSource {
        class Item(val value: String, val label: Phrase?)
    }

    /** They are rows of a list or entries of a repeat. */
    class Listed(
        val nodes: XPathExpression,
        /** The same without the filter: every row that the list ever offers. */
        val allNodes: XPathExpression,
        /** The list is part of the record itself: a repeat that people fill in. */
        val isFromRecord: Boolean,
        val value: String,
        val label: String?,
        /** The label is not the words themselves, but their ID in the form's translations. */
        val isTextId: Boolean,
        val order: Order?,
        ref: String,
        /** The answers that every choice has to equal: see [Narrowing]. */
        val narrowedBy: List<TreeReference>,
        /** The rows that equal these answers, whatever else the filter asks; null when there are no such answers. */
        val certain: Listed?,
        /** Its filter looks at entries around the question other than the one that the question is in. */
        val seesOtherEntries: Boolean,
        /** Its filter decides about each row by itself, and not by which others it lets through. */
        goesByRow: Boolean
    ) : ChoiceSource {
        /** The way to the rows that are choices, when each can be asked for alone whether it is offered. */
        val way: TreeReference? = if (goesByRow) (nodes as? XPathPathExpr)?.reference else null

        /** Fields of the record that the list follows: those that its filter looks at, and the values in its entries. */
        val watched: List<TreeReference> = fieldsIn(nodes, ref) + if (isFromRecord) valuesIn(ref) else emptyList()

        private fun fieldsIn(rule: XPathExpression, ref: String): List<TreeReference> =
            XPathConditional(rule).getTriggers(Places.refOf(ref)).filter { it.instanceName == null }

        /** Where each entry holds what is chosen by it, such as the name of a person. Nowhere when that is no field. */
        private fun valuesIn(ref: String): List<TreeReference> {
            if (!value.split('/').all { SearchCall.COLUMN.matches(it.removePrefix("@")) }) return emptyList()
            return fieldsIn(allNodes, ref).map { Places.refOf("${Places.generic(it)}/$value") }
        }
    }

    /** A random order; the same each time when there is a [seed]. */
    class Order(val seed: GuardedRule?)
}

/** Reads the choices of a question: written ones, a list, and the two ways that keep a list in a file of its own. */
internal class ChoiceReader(
    private val rules: RuleReader,
    private val phrases: PhraseReader,
    private val lists: ListSources,
    private val translations: Translations,
    private val language: String
) {
    fun read(control: Element, ref: String, search: String?): ChoiceSource? {
        control.attribute("query")?.let { return external(it, ref) }
        search?.let { return searched(control, ref, it) }
        val itemset = control.first("itemset")
        if (itemset != null) return listed(itemset, ref)
        val items = control.elementsNamed("item").map { item ->
            ChoiceSource.Written.Item(item.first("value")?.words?.trim().orEmpty(), phrases.inside(item, "label", ref))
        }
        return if (items.isEmpty()) null else ChoiceSource.Written(items)
    }

    private fun listed(itemset: Element, ref: String): ChoiceSource {
        val source = itemset.setting("nodeset") ?: throw unsupportedChoices(ref, "a list that is not named")
        val label = itemset.first("label")?.setting("ref")
        val textId = label?.let { TEXT_ID.find(it)?.groupValues?.get(1)?.trim() }
        val value = itemset.first("value")?.setting("ref") ?: "name"
        return listed(source, columnOf(value), (textId ?: label)?.let(::columnOf), textId != null, ref)
    }

    private fun listed(source: String, value: String, label: String?, isTextId: Boolean, ref: String): ChoiceSource {
        var nodes = XPath.readOrNull(source)
        var order: ChoiceSource.Order? = null
        if (nodes is Expression.Call && nodes.name == "randomize") {
            val seed = nodes.args.getOrNull(1)?.let(XPath::write)
            order = ChoiceSource.Order(seed?.let { rules.read(it, ref, RuleKind.SHOWN) })
            nodes = nodes.args.firstOrNull()
        }
        if (nodes != null && nodes !is Expression.Path) throw unsupportedChoices(ref, source)
        val list = ((nodes as? Expression.Path)?.head as? Expression.Call)?.takeIf { it.name == "instance" }
        XPath.literal(list?.args?.firstOrNull())?.let { lists.mustHaveColumn(it, value) }
        val path = (nodes as? Expression.Path)?.let { if (list == null) withAllEntries(besideOwn(it, ref)) else it }
        val expression = rules.readPlain(path?.let(XPath::write) ?: source, ref)
        val all = path?.let { rules.readPlain(XPath.write(allOf(it, isFromRecord = list == null)), ref) } ?: expression
        val narrowedBy = path?.let(XPath::withoutPrefixes)?.let { Narrowing.placesIn(it as Expression.Path, ref) }
            .orEmpty().map(Places::refOf)

        val seesOthers = nodes != null && rules.seesOthers(nodes, ref)
        val goesByRow = path != null && goesByRow(path)

        fun rows(nodes: XPathExpression, order: ChoiceSource.Order?, certain: ChoiceSource.Listed?) =
            ChoiceSource.Listed(
                nodes, all, list == null, value, label, isTextId, order, ref, narrowedBy, certain, seesOthers, goesByRow
            )
        if (path == null || narrowedBy.isEmpty()) return rows(expression, order, null)
        val certain = rules.readPlain(XPath.write(filtered(path) { Narrowing.certainOf(it, ref) }), ref)
        return rows(expression, order, rows(certain, null, null))
    }

    /** Not so for `[1]`, nor for a place among those that an earlier filter lets through. */
    private fun goesByRow(nodes: Expression.Path): Boolean {
        val filters = nodes.steps.filterIsInstance<Step.Predicate>().map { it.rule }
        var looksAtPlaces = false
        for (filter in filters) {
            XPath.visit(filter) { if (it is Expression.Call && it.name in PLACES) looksAtPlaces = true }
        }
        return filters.all(RuleWriter::isYesOrNo) && (filters.size <= 1 || !looksAtPlaces)
    }

    /**
     * `..[age > 17]`, for a question within an entry, means the entries beside its own, as pyxform writes it, and
     * `../about[age > 17]` the group "about" in each of them. The engine would look in the own entry only, so this
     * names their repeat: `../../person/about[age > 17]`. For the dots of `..` pyxform puts a single one in the
     * conditions too, so that `./././hh/size` there means `current()/../../../hh/size`.
     */
    private fun besideOwn(nodes: Expression.Path, ref: String): Expression.Path {
        val path = XPath.leading(nodes)
        if (nodes.head != null || !path.startsWith("..")) return nodes
        val place = XPath.resolve(ref, path)
        val repeat = rules.around(place)
        if (repeat.isEmpty() || !"${XPath.top(ref, path)}/".startsWith("$repeat/")) return nodes
        val conditions = nodes.steps.dropWhile { it is Step.Word }.map { step ->
            if (step !is Step.Predicate || !ONLY_UPWARDS.matches(path)) return@map step
            Step.Predicate(XPath.map(step.rule) { if (it is Expression.Path) withAllDots(it, path) else it })
        }
        val around = repeat.substringBeforeLast('/')
        val beside = XPath.read(XPath.relative(ref, around) + place.removePrefix(around)) as Expression.Path
        return beside.copy(steps = beside.steps + conditions)
    }

    private fun withAllDots(path: Expression.Path, source: String): Expression.Path {
        val found = if (path.head == null) DOTS_FIRST.matchEntire(XPath.leading(path)) else null
        val (up, down) = (found ?: return path).destructured
        val steps = up.split('/').joinToString("/") { if (it == ".") source else it }
        val start = XPath.read("current()/$steps$down") as Expression.Path
        return start.copy(steps = start.steps + path.steps.dropWhile { it is Step.Word })
    }

    /** Every row that the list ever offers. */
    private fun allOf(nodes: Expression.Path, isFromRecord: Boolean): Expression.Path =
        filtered(nodes) { emptyList() }.let { if (isFromRecord) withAllEntries(it) else it }

    /**
     * To the engine a path without a filter means the entry that the question itself is in. A list is about all of
     * them, also when a form asks for `/data/person` as it stands.
     */
    private fun withAllEntries(nodes: Expression.Path): Expression.Path = when (nodes.steps.lastOrNull()) {
        is Step.Predicate -> nodes
        else -> nodes.copy(steps = nodes.steps + Step.Predicate(Expression.Call("true", emptyList())))
    }

    /** The same list with other filters. */
    private fun filtered(nodes: Expression.Path, change: (Step.Predicate) -> List<Step>): Expression.Path = nodes.copy(
        steps = nodes.steps.flatMap { if (it is Step.Predicate && !it.picksList) change(it) else listOf(it) }
    )

    /** Tells the lists in one file apart, as [external] does. */
    private val Step.picksList: Boolean
        get() {
            val rule = (this as? Step.Predicate)?.rule as? Expression.Binary ?: return false
            return rule.operator == "=" && XPath.plainPath(rule.left) == LIST_NAME
        }

    /**
     * `select_one_external` is written as a text question with a query over the form's `itemsets.csv`, where every
     * list is told apart by the column `list_name`.
     */
    private fun external(query: String, ref: String): ChoiceSource {
        val (_, list, conditions) = QUERY.find(query)?.groupValues?.drop(1) ?: throw unsupportedChoices(ref, query)
        if (lists.has(list)) return listed(query.trim(), "name", "label", false, ref)
        if (!lists.has(EXTERNAL)) lists.add(EXTERNAL, EXTERNAL_FILE) { withOneLabel(lists.table(EXTERNAL_FILE)) }
        val source = "instance('$EXTERNAL')/root/item[$LIST_NAME = ${XPath.quote(list)}]$conditions"
        return listed(source, "name", "label", false, ref)
    }

    /**
     * With translations that file has `label::English (en)` and so on instead of `label`: the form's own language
     * is taken.
     */
    private fun withOneLabel(table: ListTable): ListTable {
        val labels = table.columns.filter { it.startsWith(LABEL_IN) }
        if (table.has("label") || labels.isEmpty()) return table
        return table.renamed(labels.firstOrNull { it.removePrefix(LABEL_IN).trim() == language } ?: labels[0], "label")
    }

    /**
     * Fills the choices from the file that a `search(…)` appearance names. In such a form the choice with a word as
     * its value names the columns to use, and those with a whole number are choices of their own, such as "other"
     * beside a list of villages.
     */
    private fun searched(control: Element, ref: String, search: String): ChoiceSource {
        val call = SearchCall.read(search, ref) ?: throw unsupportedChoices(ref, search)
        val rows = control.elementsNamed("item").map { Row(fixed(it, "value"), fixed(it, "label")) }
        val at = rows.indexOfFirst { !it.isOwn }
        if (at < 0 || rows.count { !it.isOwn } > 1 || !SearchCall.COLUMN.matches(rows[at].value)) {
            throw unsupportedChoices(ref, search)
        }
        val value = rows[at].value
        val named = rows[at].label.split(SPACES)[0]
        val label = if (SearchCall.COLUMN.matches(named)) named else value
        val own = rows.filter(Row::isOwn)
        val list = if (own.isEmpty()) call.list else "${call.list}+${ref.replace('/', '.')}"
        if (!lists.has(list)) {
            lists.add(list, call.file) {
                fun cells(from: List<Row>) = from.map { mapOf(value to it.value, label to it.label) }
                lists.table(call.file).between(cells(rows.take(at)), cells(rows.drop(at + 1)))
            }
        }
        val always = own.joinToString(" or ") { "$value = ${XPath.quote(it.value)}" }
        val filter = when {
            call.conditions.isEmpty() -> ""
            always.isEmpty() -> "[${call.conditions}]"
            else -> "[($always) or (${call.conditions})]"
        }
        return listed("instance(${XPath.quote(list)})/root/item$filter", value, label, false, ref)
    }

    private class Row(val value: String, val label: String) {
        val isOwn = WHOLE_NUMBER.matches(value)
    }

    /** The words in the language that the form opens in. */
    private fun fixed(item: Element, name: String): String = when (val phrase = phrases.inside(item, name, "")) {
        null -> ""
        is Phrase.Listed -> translations.fixedWords(phrase.id)
        is Phrase.Written -> phrase.wording.fixed.orEmpty().trim()
    }

    private companion object {
        const val EXTERNAL = "itemsets"
        const val EXTERNAL_FILE = "itemsets.csv"
        const val LABEL_IN = "label::"
        const val LIST_NAME = "list_name"
        val PLACES = setOf("position", "last")
        val ONLY_UPWARDS = Regex("""\.\.(?:/\.\.)*""")
        val DOTS_FIRST = Regex("""(\.(?:/\.\.?)+)(/.+)""")
        val QUERY = Regex("""^\s*instance\(\s*(['"])(.*?)\1\s*\)/root/item([\s\S]*)$""")
        val TEXT_ID = Regex("""^\s*jr:itext\((\s*[^)'"\s][^)'"]*)\)\s*$""")
        val WHOLE_NUMBER = Regex("""-?\d+""")
        val SPACES = Regex("""[\s,]+""")

        fun columnOf(ref: String): String = XPath.withoutPrefixes(ref.trim()).removePrefix("./")
    }
}

/** `search('fruits', 'contains', 'name', /data/typed, 'kind', /data/kind)` */
internal class SearchCall private constructor(
    val list: String,
    /** Which rows, or empty for all of them. */
    val conditions: String
) {
    val file: String get() = csvName(list)

    companion object {
        val COLUMN = Regex("""[\p{L}_][\p{L}\p{N}\p{M}_.\-]*""")
        private const val CAPITALS = "'ABCDEFGHIJKLMNOPQRSTUVWXYZ', 'abcdefghijklmnopqrstuvwxyz'"

        /** Null when it is written in a way that is not supported. */
        fun read(text: String, ref: String): SearchCall? {
            val call = XPath.readOrNull(text) as? Expression.Call ?: return null
            val list = XPath.literal(call.args.firstOrNull())?.replace(Regex("(?i)\\.csv$"), "")?.ifEmpty { null }
            if (call.name != "search" || list == null) return null
            return conditions(call.args.map { XPath.map(it) { part -> inFull(part, ref) } })?.let {
                SearchCall(list, it)
            }
        }

        /** The paths are moved into the filter of another list, so they cannot stay relative. */
        private fun inFull(e: Expression, ref: String): Expression =
            XPath.plainPath(e)?.let { XPath.read(XPath.resolve(ref, it)) } ?: e

        private fun conditions(args: List<Expression>): String? {
            if (args.size == 1) return ""
            if (args.size != SHORT && args.size != LONG) return null
            val kind = XPath.literal(args[1])?.lowercase() ?: return null
            val columns = XPath.literal(args[2]).orEmpty().split(Regex("""[\s,]+""")).filter(COLUMN::matches)
            val value = XPath.write(args[3])
            val rule =
                columns.map { condition(kind, it, value) ?: return null }.joinToString(" or ").ifEmpty { return null }
            if (args.size == SHORT) return rule
            val column = XPath.literal(args[4])?.takeIf(COLUMN::matches) ?: return null
            return "($rule) and $column = ${XPath.write(args[5])}"
        }

        /** Capital letters are no different in ODK Collect's search, except for `matches`. */
        private fun condition(kind: String, column: String, value: String): String? {
            fun small(text: String) = "translate($text, $CAPITALS)"
            return when (kind) {
                "matches" -> "$column = $value"
                "contains" -> "contains(${small(column)}, ${small(value)})"
                "startswith" -> "starts-with(${small(column)}, ${small(value)})"
                "endswith" -> "ends-with(${small(column)}, ${small(value)})"
                else -> null
            }
        }

        private const val SHORT = 4
        private const val LONG = 6
    }
}
