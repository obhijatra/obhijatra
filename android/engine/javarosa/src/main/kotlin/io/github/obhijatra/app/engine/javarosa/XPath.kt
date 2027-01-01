// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

/**
 * The XPath of a form's rules, taken apart so that it can be put in other words before the form engine sees it.
 * Nothing is evaluated here.
 */
internal sealed interface Expression {
    /** A literal or a number, as written. */
    data class Constant(val text: String) : Expression

    data class Binary(val operator: String, val left: Expression, val right: Expression) : Expression

    data class Minus(val of: Expression) : Expression

    data class Brackets(val inside: Expression) : Expression

    data class Call(val name: String, val args: List<Expression>) : Expression

    /** `/data/hh[age > 5]/name`: what it starts from, if that is not a step, then its steps and predicates. */
    data class Path(val head: Expression?, val steps: List<Step>) : Expression
}

internal sealed interface Step {
    /** A name, a dot or a separator. */
    data class Word(val text: String) : Step

    data class Predicate(val rule: Expression) : Step
}

internal class NotXPath(message: String) : Exception(message)

private const val NAME = """[\p{L}_][\p{L}\p{N}\p{M}_.\-·]*"""
private val TOKEN = Regex(
    """"[^"]*"|'[^']*'|\d+(?:\.\d*)?|\.\d+|$NAME(?::(?!:)(?:$NAME|\*))?|::|//|\.\.|[!<>]=|\S"""
)
private val IS_NAME = Regex("""$NAME(?::(?:$NAME|\*))?""")
private val IS_CONSTANT = Regex("""["']|\.?\d""")
private val PREFIX = Regex("$NAME:(?!:)")
private val NODE_TESTS = setOf("text", "node", "comment", "processing-instruction")
private val LONE_STEPS = setOf(".", "..", "@", "*")

/** The place of the star in `instance('villages')/root/` and a star. */
private val ROWS = listOf("/", "root", "/").size

/** The dots with which a path begins. */
private val UPWARDS = Regex("""^[./]+""")

/** Loosest first. */
private val OPERATORS = listOf(
    setOf("or"),
    setOf("and"),
    setOf("=", "!="),
    setOf("<", "<=", ">", ">="),
    setOf("+", "-"),
    setOf("*", "div", "mod"),
    setOf("|")
)

private class ExpressionReader(private val tokens: List<String>) {
    private var at = 0

    private val next: String? get() = tokens.getOrNull(at)

    fun whole(): Expression {
        val expression = binary(0)
        if (at < tokens.size) throw NotXPath("unexpected ${tokens[at]}")
        return expression
    }

    private fun take(expected: String? = null): String {
        val token = next
        if (token == null || (expected != null && token != expected)) {
            throw NotXPath("expected ${expected ?: "more"}, found ${token ?: "the end"}")
        }
        at++
        return token
    }

    private fun binary(level: Int): Expression {
        val operators = OPERATORS.getOrNull(level) ?: return path()
        // A minus sign binds more tightly than `*` and less tightly than `|`.
        if (level == OPERATORS.lastIndex && next == "-") {
            at++
            return Expression.Minus(binary(level))
        }
        var left = binary(level + 1)
        while (next in operators) {
            val operator = take()
            left = Expression.Binary(operator, left, binary(level + 1))
        }
        return left
    }

    private fun path(): Expression {
        val head = primary()
        val steps = ArrayList<Step>()
        if (head != null) {
            predicates(steps)
        } else if (next != "/" && next != "//") {
            step(steps)
        }
        while (next == "/" || next == "//") {
            steps.add(Step.Word(take()))
            if (startsStep()) step(steps)
        }
        return if (head != null && steps.isEmpty()) head else Expression.Path(head, steps)
    }

    private fun startsStep(): Boolean = next?.let { it in LONE_STEPS || IS_NAME.matches(it) } ?: false

    private fun step(steps: MutableList<Step>) {
        if (!startsStep()) throw NotXPath("unexpected ${next ?: "end"}")
        var step = take()
        if (step == "@") step += take()
        if (next == "::") step += take() + take()
        if (next == "(") step += take() + take(")")
        steps.add(Step.Word(step))
        predicates(steps)
    }

    private fun predicates(steps: MutableList<Step>) {
        while (next == "[") {
            at++
            steps.add(Step.Predicate(binary(0)))
            take("]")
        }
    }

    private fun primary(): Expression? {
        val token = next ?: throw NotXPath("unexpected end")
        if (token == "(") {
            at++
            val inside = binary(0)
            take(")")
            return Expression.Brackets(inside)
        }
        if (IS_CONSTANT.matchesAt(token, 0)) return Expression.Constant(take())
        if (!IS_NAME.matches(token) || token in NODE_TESTS || tokens.getOrNull(at + 1) != "(") return null
        val name = take()
        take("(")
        val args = ArrayList<Expression>()
        while (next != ")") {
            if (args.isNotEmpty()) take(",")
            args.add(binary(0))
        }
        at++
        return Expression.Call(name, args)
    }
}

internal object XPath {
    /** @throws NotXPath */
    fun read(text: String): Expression = ExpressionReader(TOKEN.findAll(text).map { it.value }.toList()).whole()

    fun readOrNull(text: String): Expression? = try {
        read(text)
    } catch (_: NotXPath) {
        null
    }

    fun write(e: Expression): String = buildString { write(e, this) }

    private fun write(e: Expression, into: StringBuilder) {
        when (e) {
            is Expression.Constant -> into.append(e.text)

            is Expression.Binary -> {
                write(e.left, into)
                into.append(' ').append(e.operator).append(' ')
                write(e.right, into)
            }

            is Expression.Minus -> write(e.of, into.append('-'))

            is Expression.Brackets -> {
                write(e.inside, into.append('('))
                into.append(')')
            }

            is Expression.Call -> {
                into.append(e.name).append('(')
                e.args.forEachIndexed { i, arg -> write(arg, if (i > 0) into.append(", ") else into) }
                into.append(')')
            }

            is Expression.Path -> {
                e.head?.let { write(it, into) }
                for (step in e.steps) {
                    when (step) {
                        is Step.Word -> into.append(step.text)
                        is Step.Predicate -> write(step.rule, into.append('[')).also { into.append(']') }
                    }
                }
            }
        }
    }

    /** The same expression with every part of it changed, the innermost first. A part that [stays] is left whole. */
    fun map(e: Expression, stays: (Expression) -> Boolean = { false }, change: (Expression) -> Expression): Expression {
        fun inner(part: Expression) = map(part, stays, change)
        if (stays(e)) return e
        return change(
            when (e) {
                is Expression.Constant -> e

                is Expression.Binary -> e.copy(left = inner(e.left), right = inner(e.right))

                is Expression.Minus -> e.copy(of = inner(e.of))

                is Expression.Brackets -> e.copy(inside = inner(e.inside))

                is Expression.Call -> e.copy(args = e.args.map(::inner))

                is Expression.Path -> e.copy(
                    head = e.head?.let(::inner),
                    steps = e.steps.map { if (it is Step.Predicate) Step.Predicate(inner(it.rule)) else it }
                )
            }
        )
    }

    fun visit(e: Expression, look: (Expression) -> Unit) {
        map(e) {
            look(it)
            it
        }
    }

    /**
     * Whether a path asks for everything in some place: `/data/house/` and a star. The engine finds nothing there, or
     * works the rule out only once. The only star that it knows is the one that stands for the rows of a list:
     * `instance('villages')/root/` and a star.
     */
    fun takesAll(path: Expression.Path): Boolean {
        val isInList = (path.head as? Expression.Call)?.name == "instance"
        return path.steps.withIndex().any { (i, step) -> step == Step.Word("*") && !(isInList && i == ROWS) }
    }

    /** The path as text when it is only names and dots: `/data/age`, `../age`. */
    fun plainPath(e: Expression): String? {
        if (e !is Expression.Path || e.head != null || e.steps.any { it is Step.Predicate }) return null
        return e.steps.joinToString("") { (it as Step.Word).text }
    }

    /** The names and dots of a path up to its first condition. */
    fun leading(path: Expression.Path): String =
        path.steps.takeWhile { it is Step.Word }.joinToString("") { (it as Step.Word).text }

    /** How far up a path goes before it comes down again. */
    fun top(from: String, path: String): String = resolve(from, UPWARDS.find(path)?.value.orEmpty())

    /**
     * The same rule with names as this module has them everywhere: without prefixes. Forms write `orx:meta` or `meta` for
     * the same thing, and a record may choose other prefixes again. `child::meta` is a name too.
     */
    fun withoutPrefixes(e: Expression): Expression = map(e) { part ->
        if (part !is Expression.Path) return@map part
        part.copy(
            steps = part.steps.map { if (it is Step.Word) Step.Word(withoutPrefixes(inShort(it.text))) else it }
        )
    }

    private fun inShort(step: String): String = when (step) {
        "parent::node()" -> ".."
        "self::node()" -> "."
        else -> step.removePrefix("child::").replace("attribute::", "@")
    }

    /** `/data/orx:meta/orx:instanceID` as `/data/meta/instanceID`. */
    fun withoutPrefixes(path: String): String = if (':' in path) path.replace(PREFIX, "") else path

    /** The path from one node of the form to another, as XPath steps: `../age`. */
    fun relative(from: String, to: String): String {
        val a = from.split('/').drop(1)
        val b = to.split('/').drop(1)
        val same = a.zip(b).takeWhile { (x, y) -> x == y }.size
        val steps = List(a.size - same) { ".." } + b.drop(same)
        return if (steps.isEmpty()) "." else steps.joinToString("/")
    }

    /** Follows a relative path from a node of the form: `../age` from `/data/hh/name` is `/data/hh/age`. */
    fun resolve(from: String, path: String): String {
        if (path.startsWith('/')) return path
        val steps = from.split('/').drop(1).toMutableList()
        for (step in path.split('/')) {
            when (step) {
                ".." -> steps.removeLastOrNull()
                ".", "" -> Unit
                else -> steps.add(step)
            }
        }
        return "/" + steps.joinToString("/")
    }

    fun quote(text: String): String = when {
        '\'' !in text -> "'$text'"
        '"' !in text -> "\"$text\""
        else -> text.split('\'').joinToString(""", "'", """, "concat(", ")") { "'$it'" }
    }

    /** The words within quotes; null when it is not a plain literal. */
    fun literal(e: Expression?): String? {
        val text = (e as? Expression.Constant)?.text ?: return null
        return if (text.startsWith('"') || text.startsWith('\'')) text.substring(1, text.length - 1) else null
    }
}
