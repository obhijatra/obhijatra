// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.GeoPoint
import java.time.Instant
import java.time.ZoneId
import java.util.Date
import kotlin.math.abs
import kotlin.math.asin
import kotlin.math.cos
import kotlin.math.floor
import kotlin.math.min
import kotlin.math.pow
import kotlin.math.sin
import kotlin.math.sqrt
import org.javarosa.core.model.condition.EvaluationContext
import org.javarosa.core.model.condition.IFunctionHandler
import org.javarosa.core.model.instance.AbstractTreeElement
import org.javarosa.core.model.instance.TreeElement
import org.javarosa.core.model.instance.TreeReference
import org.javarosa.core.util.GeoUtils
import org.javarosa.xpath.XPathNodeset
import org.javarosa.xpath.expr.XPathFuncExpr

/**
 * Functions of the form engine that this module does itself, and the names it gives them in the rules, because
 * the engine never asks anyone else for a function whose name it knows ([RuleWriter]).
 */
internal val OWN_NAMES: Map<String, String> = mapOf(
    // The time comes from the session, so that a test, and a record, has one clock.
    "now" to "session-now",
    "today" to "session-today",
    // The engine cuts a time of day off a number as if everyone lived in Greenwich.
    "date" to "local-date",
    // A pattern can keep the phone busy without end.
    "regex" to "watched-regex",
    // The engine writes large numbers as 1.25E7.
    "concat" to "plain-concat",
    "join" to "plain-join",
    "string" to "plain-string",
    // The engine takes a place that is missing for 0, 0 in the Atlantic. Its formula for a way often comes to no number
    // between two places that are the same.
    "area" to "walked-area",
    "enclosed-area" to "walked-area",
    "distance" to "walked-distance",
    // The engine works out the whole list for each name, and changes the answer while it does.
    "jr:choice-name" to "listed-choice-name"
)

/** Days since 1970 by the calendar and the clock here. Only [RuleWriter] puts these two into a rule. */
internal const val CALENDAR_DAYS = "calendar-days"

/** The date that is so many days by the calendar after 1970. */
internal const val CALENDAR_DATE = "calendar-date"

/** What the functions need to know of the session that is open. */
internal interface RuleSurroundings {
    val deadline: Deadline

    fun now(): Long

    /** The rows of the form's file with this name, for `pulldata`. */
    fun table(fileName: String): ListTable?

    /** The words of a choice of the question at [question], a path as the form writes it. */
    fun choiceName(value: String, question: String, context: EvaluationContext): String

    /** The words with this ID in the form's translations. */
    fun translated(id: String): String
}

/** [work] gets the arguments as the engine worked them out: texts, numbers, dates or sets of nodes. */
private class OwnFunction(private val name: String, private val work: (Array<out Any>, EvaluationContext) -> Any) :
    IFunctionHandler {
    override fun getName(): String = name

    override fun getPrototypes(): List<Array<Class<*>>> = emptyList()

    override fun rawArgs(): Boolean = true

    override fun eval(args: Array<out Any>, ec: EvaluationContext): Any = work(args, ec)
}

internal fun ownFunctions(around: RuleSurroundings): List<IFunctionHandler> {
    fun own(name: String, count: IntRange, work: (Array<out Any>, EvaluationContext) -> Any): IFunctionHandler =
        OwnFunction(OWN_NAMES[name] ?: name) { args, context ->
            around.deadline.check()
            require(args.size in count) { "$name() takes $count values, not ${args.size}" }
            work(args, context)
        }
    return listOf(
        own("now", 0..0) { _, _ -> Date(around.now()) },
        own("today", 0..0) { _, _ -> startOfDay(around.now()) },
        own("date", 1..1) { args, _ -> dateOf(args[0]) },
        own(CALENDAR_DAYS, 1..1) { args, _ -> calendarDays(args[0]) },
        own(CALENDAR_DATE, 1..1) { args, _ ->
            val given = XPathFuncExpr.unpack(args[0])
            XPathFuncExpr.toDate(if (given is Double) floor(given) else given, false)
        },
        own("regex", 2..2) { args, context ->
            fits(textOf(args[0], context), textOf(args[1], context), around.deadline)
        },
        own("concat", 0..Int.MAX_VALUE) { args, context -> joined(eachOf(args.asList(), context), "") },
        own("join", 1..Int.MAX_VALUE) { args, context ->
            joined(eachOf(args.drop(1), context), textOf(args[0], context))
        },
        own("string", 1..1) { args, context -> textOf(args[0], context) },
        own("area", 1..1) { args, context ->
            waysIn(textsIn(args[0], context)).sumOf { edge ->
                val corners = edge.map { GeoUtils.LatLong(it.latitude, it.longitude) }
                GeoUtils.calculateAreaOfGPSPolygonOnEarthInSquareMeters(corners)
            }
        },
        own("distance", 1..Int.MAX_VALUE) { args, context ->
            val given = args.map { textsIn(it, context) }
            when {
                args.size == 1 -> waysIn(given[0]).sumOf(::metresAlong)

                // A way through all entries leaves out a place that is missing. Named one by one, each of them counts.
                given.any { it.isEmpty() } -> Double.NaN

                else -> metresAlong(given.flatten().map(::placeIn))
            }
        },
        own("jr:choice-name", 2..2) { args, context ->
            around.choiceName(textOf(args[0], context), textOf(args[1], context), context)
        },
        own("jr:itext", 1..1) { args, context -> around.translated(textOf(args[0], context)) },
        own("pulldata", 4..4) { args, context ->
            val (file, column, keyColumn, key) = args.map { textOf(it, context) }
            around.table(csvName(file))?.look(column, keyColumn, key).orEmpty()
        }
    )
}

/** A pattern that stands in the form was looked at when it was opened, but one can also come from an answer. */
private fun fits(text: String, pattern: String, deadline: Deadline): Boolean = try {
    Patterns.fits(text, pattern, deadline)
} catch (e: BadPattern) {
    throw IllegalArgumentException("regex(): ${e.message}", e)
}

/** `pulldata('village', …)` reads `village.csv`. */
internal fun csvName(name: String): String = if (name.endsWith(".csv", ignoreCase = true)) name else "$name.csv"

/** Whole numbers count days, and are the same date everywhere. Any other number is a moment. */
private fun dateOf(value: Any): Any {
    val number = XPathFuncExpr.unpack(value) as? Double
    val isMoment = number != null && number % 1.0 != 0.0 && abs(number) < Int.MAX_VALUE
    return if (isMoment) startOfDay((number * DAY).toLong()) else XPathFuncExpr.toDate(value, false)
}

private fun calendarDays(value: Any): Double {
    val given = XPathFuncExpr.unpack(value)
    if (given is Double) return given
    val date = XPathFuncExpr.toDate(given, true) as? Date ?: return Double.NaN
    val here = Instant.ofEpochMilli(date.time).atZone(ZoneId.systemDefault())
    return here.toLocalDate().toEpochDay() + here.toLocalTime().toNanoOfDay() / NANOSECONDS_OF_DAY
}

private const val DAY = 24 * 60 * 60 * 1000.0
private const val NANOSECONDS_OF_DAY = DAY * 1_000_000

private fun startOfDay(now: Long): Date {
    val zone = ZoneId.systemDefault()
    return Date.from(Instant.ofEpochMilli(now).atZone(zone).toLocalDate().atStartOfDay(zone).toInstant())
}

/** What is in the fields that an argument leads to, or the value that it is, without what is empty. */
private fun textsIn(arg: Any, context: EvaluationContext): List<String> =
    eachOf(listOf(arg), context).filter(String::isNotBlank)

/** Each line or shape by itself, or the one way that goes from place to place. */
private fun waysIn(texts: List<String>): List<List<GeoPoint>> {
    val ways = if (texts.any { ';' in it }) texts else listOf(texts.joinToString(";"))
    return ways.map { way -> way.split(';').filter(String::isNotBlank).map(::placeIn) }
}

private fun placeIn(text: String): GeoPoint = requireNotNull(Answers.readPlace(text)) { "\"$text\" is no place" }

private fun metresAlong(places: List<GeoPoint>): Double = places.zipWithNext(::metresBetween).sum()

private fun metresBetween(from: GeoPoint, to: GeoPoint): Double {
    val up = sin(Math.toRadians(to.latitude - from.latitude) / 2).pow(2)
    val along = sin(Math.toRadians(to.longitude - from.longitude) / 2).pow(2)
    val part = up + cos(Math.toRadians(from.latitude)) * cos(Math.toRadians(to.latitude)) * along
    return 2 * EARTH * asin(min(1.0, sqrt(part)))
}

/** The radius of the earth in metres that the engine reckons with. */
private const val EARTH = 6_378_100.0

/** The one set of nodes, or each of the values. */
private fun eachOf(args: List<Any>, context: EvaluationContext): List<String> {
    val nodes = args.singleOrNull() as? XPathNodeset ?: return args.map { textOf(it, context) }
    return nodes.references.map { writtenAt(it, context) }
}

/** Forty rules that each double the text of the one before would fill the memory of any phone. */
private fun joined(texts: List<String>, separator: String): String {
    val length = texts.sumOf { it.length.toLong() + separator.length }
    require(length <= MOST_CHARACTERS) { "a text would be longer than $MOST_CHARACTERS characters" }
    return texts.joinToString(separator)
}

private const val MOST_CHARACTERS = 250_000

/** A value as a rule writes it into a text. For a field that is what is in it; of several, the first one's. */
internal fun textOf(value: Any?, context: EvaluationContext): String = when (value) {
    is XPathNodeset -> value.references.firstOrNull()?.let { writtenAt(it, context) }.orEmpty()
    is Double -> Values.text(value)
    else -> XPathFuncExpr.toString(value)
}

private fun writtenAt(ref: TreeReference, context: EvaluationContext): String {
    val node: AbstractTreeElement<*>? = context.resolveReference(ref)
    return (node as? TreeElement)?.let(Values::inRules).orEmpty()
}
