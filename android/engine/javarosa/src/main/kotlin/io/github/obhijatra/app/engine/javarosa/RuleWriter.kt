// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.javarosa.Expression.Binary
import io.github.obhijatra.app.engine.javarosa.Expression.Brackets
import io.github.obhijatra.app.engine.javarosa.Expression.Call
import io.github.obhijatra.app.engine.javarosa.Expression.Constant
import io.github.obhijatra.app.engine.javarosa.Expression.Minus
import io.github.obhijatra.app.engine.javarosa.Expression.Path

/** What the rules of one form have to be read with. */
internal class FormFacts(
    /** Paths of every repeat. */
    val repeats: Set<String>,
    /** Paths of every field, and what is in it. */
    val fields: Map<String, Content>,
    /** The root's `version`, for `version()`. */
    val version: String
)

/** What is calculated is [CALCULATED], unless the rule says more: that it is a number ([COUNTED]) or a yes or no. */
internal enum class Content { TEXT, NUMBER, CALCULATED, COUNTED, YES_OR_NO }

/**
 * Puts the rules about one field of a form in words that the form engine knows. Most need no change. These do:
 *
 * - functions that other tools have under other names;
 * - functions that must obey this app: they cannot run for ever, take the time from the session and write numbers
 *   in full ([OWN_NAMES]);
 * - a field worked out as yes or no holds 1 or 0, but some forms compare it with `'true'` or `true()`, or ask for
 *   it on its own. In a record that is opened again it is a text, and the text `0` would count as yes;
 * - `/data/person[2]/age`, which says which entry by its number;
 * - `/data/person/age` in the filter of a list from a file means the age in this entry of `person`. The engine
 *   would look at everyone's;
 * - `../../hh/age`, within an entry of `hh`, means the age in this entry where one value is needed. The engine would
 *   stop as soon as there is a second household;
 * - `./job[hours > 3]`, as pyxform writes it in the filter of a list, without the dot, at which the engine stops;
 * - `person[income]` and `job[hours > 3]`, a path for a condition: whether something is there that is not 0;
 * - ODK's help adds days with `date(decimal-date-time(x) + 30)`. East of Greenwich that would be a day too early,
 *   because the day there begins before the one in Greenwich. The calendar here is what is meant.
 */
internal class RuleWriter(private val facts: FormFacts, private val ref: String) {
    /**
     * [decides] is for rules such as `relevant`, whose answer is yes or no, and [fillsDate] for those that give the
     * value of a date. Functions that this app does not have are added to [missing].
     */
    fun rewrite(rule: Expression, decides: Boolean, fillsDate: Boolean, missing: MutableSet<String>): Expression {
        val standard = XPath.map(rule) { if (it is Call) standard(it) ?: it else it }
        missing.addAll(unknownIn(standard))
        val numbered = XPath.map(standard) { if (it is Path) withoutDot(it) else named(it) }
        val read = read(numbered, decides, Place(ref, isInPredicate = false))
        val counted = XPath.map(read) { if (it is Call && it.name == "date") byCalendar(it.args) ?: it else it }
        val dated = if (fillsDate) byCalendar(listOf(counted)) ?: counted else counted
        return XPath.map(dated) { if (it is Call) it.copy(name = OWN_NAMES[it.name] ?: it.name) else it }
    }

    /**
     * The date that these days lead to, counted by the calendar; null when no date is turned into days there. What is
     * given to `format-date()` is a moment and no count of days: it shows the day that this moment has here.
     */
    private fun byCalendar(days: List<Expression>): Call? {
        var hasFound = false
        val counted = days.map { rule ->
            XPath.map(rule, stays = { it is Call && it.name in SHOWING_DATES }) { part ->
                if (part is Call && part.name == "decimal-date-time") {
                    hasFound = true
                    part.copy(name = CALENDAR_DAYS)
                } else {
                    part
                }
            }
        }
        return if (hasFound) Call(CALENDAR_DATE, counted) else null
    }

    /**
     * Where a part of a rule stands. [at] is the form's field that `.` means there; null within other lists. A path
     * means all entries if it [isOfAll], as in `count()`, and not one value.
     */
    private data class Place(val at: String?, val isInPredicate: Boolean, val isOfAll: Boolean = false)

    // ---- Functions with other names ----

    private fun standard(call: Call): Expression? = standardText(call.name, call.args)?.let(XPath::read)

    private fun standardText(name: String, args: List<Expression>): String? {
        val (a, b, c) = List(3) { i -> args.getOrNull(i)?.let(XPath::write).orEmpty() }
        val plain = CONDITIONAL[name]
        if (plain != null && args.size == 2) return "$plain(${filtered(args[0], args[1])})"
        return when ("$name/${args.size}") {
            "join-if/3" -> "join($a, ${filtered(args[1], args[2])})"

            "index/0" -> index()

            "version/0" -> XPath.quote(facts.version)

            "linebreak/0" -> "'\n'"

            "empty/1" -> "(string-length($a) = 0)"

            "distance-between/2" -> "distance($a, $b)"

            "choice-label/2" -> "jr:choice-name($b, ${XPath.quote(a)})"

            "count-items/2" ->
                "if(string-length($b) = 0, 0, string-length($b) - string-length(translate($b, $a, '')) + 1)"

            "item-present/3" -> "if(contains(concat($a, $b, $a), concat($a, $c, $a)), 1, 0)"

            else -> null
        }
    }

    /** Some entries of a repeat only. The rule's own paths start from this field, not from those entries. */
    private fun filtered(nodes: Expression, rule: Expression): String {
        val absolute = XPath.map(rule) { part ->
            XPath.plainPath(part)?.let { XPath.read(XPath.resolve(ref, it)) } ?: part
        }
        return "${XPath.write(nodes)}[${XPath.write(absolute)}]"
    }

    private fun index(): String? = sharedRepeat(ref, ref)?.let { "position(${XPath.relative(ref, it)})" }

    // ---- Paths, and yes or no ----

    private fun withoutDot(path: Path): Path {
        val (dot, slash, name) = List(3) { path.steps.getOrNull(it) }
        val isNamed = name is Step.Word && !name.text.startsWith(".")
        val hasDot = path.head == null && dot == Step.Word(".") && slash == Step.Word("/") && isNamed
        return if (hasDot) path.copy(steps = path.steps.drop(2)) else path
    }

    /** `person[2]` is the second one. The engine would find none, because `2` is neither yes nor no. */
    private fun whichOne(rule: Expression, place: Place): Expression =
        if (isNumber(rule, place)) Binary("=", Call("position", emptyList()), Brackets(rule)) else rule

    /** A field on its own gives no number of an entry: `person[income]` asks whether something is there. */
    private fun isNumber(e: Expression, place: Place): Boolean = when (e) {
        is Constant -> XPath.literal(e) == null
        is Minus -> true
        is Brackets -> isNumber(e.inside, place)
        is Binary -> e.operator in ARITHMETIC
        is Call -> e.name in NUMBERS || givenOn(e).let { it.isNotEmpty() && it.all { a -> holdsNumber(a, place) } }
        is Path -> false
    }

    private fun holdsNumber(e: Expression, place: Place): Boolean =
        isNumber(e, place) || contentOf(e, place).let { it == Content.NUMBER || it == Content.COUNTED }

    /** `jr:choice-name` takes the path of a question as a text. */
    private fun named(part: Expression): Expression {
        if (part !is Call || part.name != "jr:choice-name") return part
        val path = XPath.literal(part.args.getOrNull(1))?.let(XPath::readOrNull) as? Path ?: return part
        val steps = path.steps.map { step ->
            if (step is Step.Predicate) Step.Predicate(whichOne(step.rule, Place(null, isInPredicate = true))) else step
        }
        return part.copy(args = listOf(part.args[0], Constant(XPath.quote(XPath.write(path.copy(steps = steps))))))
    }

    private fun read(e: Expression, decides: Boolean, place: Place): Expression = when (e) {
        is Constant -> e
        is Minus -> e.copy(of = read(e.of, false, place.copy(isOfAll = false)))
        is Brackets -> e.copy(inside = read(e.inside, decides, place))
        is Binary -> readBinary(e, place)
        is Call -> e.copy(args = e.args.mapIndexed { i, a -> readArgument(e, a, i, decides, place) })
        is Path -> readPath(e, decides, place)
    }

    private fun readArgument(call: Call, a: Expression, at: Int, decides: Boolean, place: Place): Expression {
        // `indexed-repeat(name, person, 2)` names fields and repeats as a whole, then which entry of them.
        val namesAll = call.name == "indexed-repeat" && (at == 0 || at % 2 == 1)
        // `sum(if(…, ../../hh/age, ../../hh/days))` adds up all entries too: `if()` gives its branches on as they are.
        val isOfAll = "${call.name}/${call.args.size}" in OF_ALL || (call.name == "if" && at > 0 && place.isOfAll)
        return if (namesAll) a else read(a, asksYesOrNo(call, at, decides), place.copy(isOfAll = isOfAll))
    }

    private fun readBinary(e: Binary, place: Place): Expression {
        val joins = e.operator == "and" || e.operator == "or"
        val one = place.copy(isOfAll = false)
        val left = read(e.left, joins, one)
        val right = read(e.right, joins, one)
        if (e.operator != "=" && e.operator != "!=") return e.copy(left = left, right = right)
        val leftIsFlag = contentOf(e.left, place) == Content.YES_OR_NO
        val rightIsFlag = contentOf(e.right, place) == Content.YES_OR_NO
        return e.copy(
            left = if (rightIsFlag) spelledOut(left) ?: left else left,
            right = if (leftIsFlag) spelledOut(right) ?: right else right
        )
    }

    private fun readPath(e: Path, decides: Boolean, place: Place): Expression {
        val plain = StringBuilder()
        val steps = e.steps.map { step ->
            when (step) {
                is Step.Word -> step.also { plain.append(it.text) }

                is Step.Predicate -> {
                    val at = if (e.head == null) pathFrom(place.at, plain.toString()) else null
                    val inside = Place(at, isInPredicate = true)
                    val rule = read(whichOne(step.rule, inside), decides = true, inside)
                    // To the engine an answer there is neither yes nor no, and a `2` the second entry.
                    Step.Predicate(if (isYesOrNo(rule)) rule else Binary("and", rule, Constant("1")))
                }
            }
        }
        val read = Path(e.head?.let { read(it, false, place.copy(isOfAll = true)) }, steps)
        val path = inOwnEntry(read, place) ?: if (e.head == null) localised(read, place) else read
        return when {
            !decides -> path
            leadsToSeveral(e, place) -> if (place.isOfAll) path else anyOf(path, e, place)
            contentOf(e, place) in WORKED_OUT -> filledIn(path)
            else -> path
        }
    }

    /** Whether a path leads to more than one answer, as far as its words tell. The engine would stop at the second. */
    private fun leadsToSeveral(e: Path, place: Place): Boolean {
        if (e.steps.any { it is Step.Predicate }) return true
        val from = if (isFromField(e)) ref else place.at
        val to = fieldOf(e, place) ?: return false
        return to !in facts.fields ||
            facts.repeats.any { "$to/".startsWith("$it/") && !"${from.orEmpty()}/".startsWith("$it/") }
    }

    /** `job[hours > 3]` on its own asks whether there is such a job, and `job/hours` whether one of them has hours. */
    private fun anyOf(path: Path, e: Path, place: Place): Expression {
        val field = fieldOf(e, place)
        // An entry, a group or the row of a list is there, whatever is in it.
        val isPart = if (field == null) e.steps.last() is Step.Predicate else field !in facts.fields
        val rule = when (contentOf(e, place)) {
            null, Content.TEXT -> "string-length(.) > 0"
            else -> "string-length(.) > 0 and . != 0"
        }
        val found = if (isPart) path else path.copy(steps = path.steps + Step.Predicate(XPath.read(rule)))
        return Brackets(Binary(">", Call("count", listOf(found)), Constant("0")))
    }

    /**
     * `../../hh/age` as the age in this entry of `hh`. It is how pyxform names an answer of the own household in the
     * conditions of a list from a repeat. A path with a condition of its own looks among all entries, and one with
     * `//` at any depth.
     */
    private fun inOwnEntry(e: Path, place: Place): Path? {
        val path = plainPath(e)
        val from = if (isFromField(e)) ref else place.at
        if (place.isOfAll || path == null || from == null || path.startsWith('/') || "//" in path) return null
        val to = XPath.resolve(from, path)
        val repeat = sharedRepeat(from, to)
        if (repeat == null || XPath.top(from, path).length >= repeat.length) return null
        val near = XPath.read(XPath.relative(from, to)) as Path
        return if (isFromField(e)) Path(e.head, listOf(Step.Word("/")) + near.steps) else near
    }

    /** `/data/person/age` as the age in this entry, in the filter of another list. */
    private fun localised(e: Path, place: Place): Path {
        if (place.at != null || !place.isInPredicate) return e
        val path = XPath.leading(e)
        if (!path.startsWith('/') || path.startsWith("//")) return e
        val repeat = sharedRepeat(ref, path)
        if (repeat == null || repeat == path) return e
        val start = XPath.read("current()/${XPath.relative(ref, path)}") as Path
        return start.copy(steps = start.steps + e.steps.dropWhile { it is Step.Word })
    }

    /** The form's field that a path leads to, whatever conditions it has on the way; null in other lists. */
    private fun fieldOf(e: Path, place: Place): String? = fieldFrom(if (isFromField(e)) ref else place.at, e)

    private fun contentOf(e: Expression, place: Place): Content? =
        (e as? Path)?.let { fieldOf(it, place) }?.let { facts.fields[it] }

    private fun filledIn(e: Expression): Expression {
        val path = XPath.write(e)
        return XPath.read("(string-length($path) > 0 and $path != 0)")
    }

    /** The innermost repeat that both fields are in, or are. */
    private fun sharedRepeat(a: String, b: String): String? = generateSequence(a) { it.substringBeforeLast('/') }
        .takeWhile { it.isNotEmpty() }
        .firstOrNull { it in facts.repeats && "$b/".startsWith("$it/") }

    companion object {
        /**
         * What the form engine evaluates, and what this module adds to it (OwnFunctions). Any other name in a form
         * would stop the form when it comes to the question.
         */
        private val KNOWN = """
            abs acos area asin atan atan2 base64-decode boolean boolean-from-string checklist coalesce concat
            contains cos count count-non-empty count-selected current date date-time decimal-date-time decimal-time
            depend digest distance enclosed-area ends-with exp exp10 extract-signed false format-date
            format-date-time geofence if indexed-repeat instance int is-selected jr:choice-name jr:itext join log
            log10 max min normalize-space not now number once pi position pow property pulldata random randomize
            regex round selected selected-at sin sqrt starts-with string string-length substr substring-after
            substring-before sum tan today translate true uuid weighted-checklist
        """.trim().split(Regex("""\s+""")).toSet()

        private val YES_OR_NO = setOf(
            "boolean", "boolean-from-string", "checklist", "contains", "ends-with", "false", "geofence",
            "is-selected", "not", "regex", "selected", "starts-with", "true", "weighted-checklist"
        )

        private val WORKED_OUT = setOf(Content.CALCULATED, Content.COUNTED, Content.YES_OR_NO)

        private val ARITHMETIC = setOf("+", "-", "*", "div", "mod")

        private val NUMBERS = """
            abs acos area asin atan atan2 cos count count-if count-items count-non-empty count-selected
            decimal-date-time decimal-time distance distance-between enclosed-area exp exp10 index int item-present
            log log10 max max-if min min-if number pi position pow random round sin sqrt string-length sum sum-if tan
        """.trim().split(Regex("""\s+""")).toSet()

        /** Functions that take all entries that a path leads to, by the number of what they are given. */
        private val OF_ALL = """
            area/1 checklist/3 concat/1 count/1 count-non-empty/1 distance/1 enclosed-area/1 join/2 max/1 min/1
            position/1 randomize/1 randomize/2 sum/1 weighted-checklist/4
        """.trim().split(Regex("""\s+""")).toSet()

        private val CONDITIONAL =
            mapOf("count-if" to "count", "sum-if" to "sum", "min-if" to "min", "max-if" to "max")

        private val SHOWING_DATES = setOf("format-date", "format-date-time")

        /** Date codes that would stop the rule: `%A`, `%B` and `%Z` do not work in ODK Collect either. */
        private val UNKNOWN_DATE_CODE = Regex("%[^YymnbdeaHhMS3W%]")

        /** Whether an expression says yes or no, rather than giving a number or a text. */
        fun isYesOrNo(e: Expression): Boolean = when (e) {
            is Brackets -> isYesOrNo(e.inside)
            is Binary -> e.operator !in ARITHMETIC && e.operator != "|"
            is Call -> if (e.name == "if") e.args.size == 3 && e.args.drop(1).all(::isYesOrNo) else e.name in YES_OR_NO
            else -> false
        }

        /** What a function gives on as it is. */
        private fun givenOn(call: Call): List<Expression> = when (call.name) {
            "if" -> call.args.drop(1)
            "coalesce", "once" -> call.args
            "indexed-repeat" -> call.args.take(1)
            else -> emptyList()
        }

        /** Whether an expression at the field [ref] can come to a number, perhaps in one branch of `if()` only. */
        fun canGiveNumber(e: Expression, ref: String, isNumber: (String) -> Boolean): Boolean = when (e) {
            is Constant -> XPath.literal(e) == null
            is Minus -> true
            is Brackets -> canGiveNumber(e.inside, ref, isNumber)
            is Binary -> e.operator in ARITHMETIC
            is Call -> e.name in NUMBERS || givenOn(e).any { canGiveNumber(it, ref, isNumber) }
            is Path -> fieldFrom(ref, e)?.let(isNumber) == true
        }

        /** Functions, and the operator `|`, that would come to nothing. */
        private fun unknownIn(rule: Expression): Set<String> {
            val found = LinkedHashSet<String>()
            XPath.visit(rule) { e ->
                if (e is Call && e.name !in KNOWN) found.add("${e.name}()")
                if (e is Call) found.addAll(unknownDateCodes(e))
                if (e is Binary && e.operator == "|") found.add("|")
            }
            return found
        }

        private fun unknownDateCodes(call: Call): List<String> {
            if (call.name !in SHOWING_DATES) return emptyList()
            val codes = XPath.literal(call.args.getOrNull(1)) ?: return emptyList()
            return UNKNOWN_DATE_CODE.findAll(codes).map { "${call.name}(… ${it.value} …)" }.toList()
        }

        /** The form's field that a path leads to; null when it starts within another list. */
        private fun fieldFrom(at: String?, e: Path): String? =
            plainPath(e.copy(steps = e.steps.filter { it is Step.Word }))?.let { pathFrom(at, it) }

        private fun isFromField(e: Path) = (e.head as? Call)?.name == "current"

        /** The path as [XPath.plainPath] has it, also behind `current()`. */
        private fun plainPath(e: Path): String? =
            XPath.plainPath(if (isFromField(e)) Path(null, e.steps.drop(1)) else e)

        private fun pathFrom(at: String?, path: String): String? =
            if (at == null && !path.startsWith('/')) null else XPath.resolve(at.orEmpty(), path)

        /** Whether an argument of a call is asked for as yes or no. */
        private fun asksYesOrNo(call: Call, at: Int, decides: Boolean): Boolean = when (call.name) {
            "not", "boolean" -> true
            "if" -> at == 0 || decides
            "checklist" -> at >= 2
            "weighted-checklist" -> at >= 2 && at % 2 == 0
            else -> false
        }

        private fun spelledOut(e: Expression): Expression? = when (XPath.literal(e) ?: (e as? Call)?.name) {
            "true" -> Constant("'1'")
            "false" -> Constant("'0'")
            else -> null
        }
    }
}
