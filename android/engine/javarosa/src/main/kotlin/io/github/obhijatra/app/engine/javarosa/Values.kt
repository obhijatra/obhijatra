// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import java.math.BigDecimal
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Date
import java.util.Locale
import org.javarosa.core.model.Constants
import org.javarosa.core.model.data.BooleanData
import org.javarosa.core.model.data.DateData
import org.javarosa.core.model.data.DateTimeData
import org.javarosa.core.model.data.DecimalData
import org.javarosa.core.model.data.GeoPointData
import org.javarosa.core.model.data.GeoShapeData
import org.javarosa.core.model.data.GeoTraceData
import org.javarosa.core.model.data.IAnswerData
import org.javarosa.core.model.data.StringData
import org.javarosa.core.model.data.TimeData
import org.javarosa.core.model.data.UncastData
import org.javarosa.core.model.instance.TreeElement
import org.javarosa.core.model.utils.DateUtils
import org.javarosa.xpath.expr.XPathFuncExpr

/**
 * Between the texts that a record holds and the values that the form engine reckons with. What a record writes is
 * decided here, because the engine writes some of it in ways that other platforms do not: numbers as `1.0E7`, and
 * every moment in the time zone the phone is in when it writes.
 */
internal object Values {
    private val DATE: DateTimeFormatter = DateTimeFormatter.ofPattern("uuuu-MM-dd", Locale.ROOT)
    private val MOMENT: DateTimeFormatter = DateTimeFormatter.ofPattern("uuuu-MM-dd'T'HH:mm:ss.SSSXXX", Locale.ROOT)

    /** Closer than this to a whole number is that number, as the engine has it. */
    private const val NO_FRACTION = 1e-12

    private const val JAVA_ENDINGS = "dDfF"

    private const val DAY_LENGTH = 10
    private val LOOKS_LIKE_A_DATE = Regex("""\d{4}-\d{2}-\d{2}(?:T\d{2}:\d{2}:\d{2}\S*)?""")

    fun text(number: Double): String {
        if (number.isNaN() || number.isInfinite()) return number.toString()
        val whole = Math.rint(number)
        if (Math.abs(number - whole) < NO_FRACTION && Math.abs(whole) < Long.MAX_VALUE.toDouble()) {
            return whole.toLong().toString()
        }
        return BigDecimal(number.toString()).stripTrailingZeros().toPlainString()
    }

    /** `23.8`, and `8.0` for a whole one, as every program writes decimals and coordinates into a record. */
    fun decimal(number: Double): String {
        val text = text(number)
        return if ('.' in text || number.isNaN() || number.isInfinite()) text else "$text.0"
    }

    fun moment(milliseconds: Long): String = write(MOMENT, milliseconds)

    fun day(milliseconds: Long): String = write(DATE, milliseconds)

    private fun write(format: DateTimeFormatter, milliseconds: Long): String =
        format.format(Instant.ofEpochMilli(milliseconds).atZone(ZoneId.systemDefault()))

    /** What the record holds for this node: its text, empty when there is none. */
    fun written(node: TreeElement): String = inField(node.value, node.dataType)

    /**
     * The same as a rule reads it, that makes a text of it: "You said 5 taka", although the record has `5.0` in a field
     * for decimals.
     */
    fun inRules(node: TreeElement): String {
        val data: IAnswerData? = node.value
        return (data?.value as? Number)?.let { text(it.toDouble()) } ?: written(node)
    }

    /** [text] as a field of this type holds it: `5.0` for `5`, where decimals can be. */
    fun inField(text: String, type: Int): String = inField(read(text, type), type)

    fun inField(data: IAnswerData?, type: Int): String = when {
        data == null -> ""

        // A date that was worked out and has no type of its own: a day, a time or a moment, whichever it looks like.
        type == Constants.DATATYPE_TEXT && data is DateTimeData && data !is AsWritten ->
            XPathFuncExpr.toString(data.value)

        type == Constants.DATATYPE_DECIMAL && data !is AsWritten && data.value is Number ->
            decimal((data.value as Number).toDouble())

        else -> written(data)
    }

    private fun written(data: IAnswerData): String = when (data) {
        is AsWritten -> data.text
        is StringData -> data.value as String
        is DecimalData -> text(data.value as Double)
        is BooleanData -> if (data.value as Boolean) "1" else "0"
        is DateTimeData -> moment((data.value as Date).time)
        is DateData -> write(DATE, (data.value as Date).time)
        is GeoPointData -> point(data)
        is GeoTraceData -> data.points.joinToString(";", transform = ::point)
        is GeoShapeData -> data.points.joinToString(";", transform = ::point)
        else -> data.uncast().string.orEmpty()
    }

    /** What a rule gave, as a field of this type would hold it. */
    fun written(value: Any, type: Int): String = inField(IAnswerData.wrapData(value, type), type)

    private fun point(data: GeoPointData): String = (data.value as DoubleArray).joinToString(" ", transform = ::decimal)

    /**
     * What a record says about a node of this type, for the engine; null when it is empty. A text that does not
     * fit the type is kept as a text: records from elsewhere may hold anything, and it must not get lost.
     */
    fun read(text: String, type: Int): IAnswerData? {
        if (text.isEmpty()) return null
        val data: IAnswerData? = try {
            typed(text, type)
        } catch (_: RuntimeException) {
            null
        }
        return data ?: StringData(text)
    }

    private fun typed(text: String, type: Int): IAnswerData? = when (type) {
        Constants.DATATYPE_INTEGER, Constants.DATATYPE_LONG, Constants.DATATYPE_DECIMAL -> number(text, type)

        Constants.DATATYPE_DATE -> DateUtils.parseDate(text)?.let { DateData(it) }

        // Also as older apps write it: `06:30:00.000+06:00`. A time in a record is what the clock showed.
        Constants.DATATYPE_TIME -> TimeData().cast(UncastData(text))

        Constants.DATATYPE_DATE_TIME -> DateUtils.parseDateTime(text)?.let { WrittenMoment(it, text) }

        Constants.DATATYPE_BOOLEAN -> BooleanData(text == "1" || text == "true")

        Constants.DATATYPE_GEOPOINT, Constants.DATATYPE_GEOTRACE, Constants.DATATYPE_GEOSHAPE ->
            IAnswerData.wrapData(text, type)

        else -> dateIn(text)?.let { WrittenMoment(it, text) }
    }

    /**
     * The date in a field without a type of its own, such as a calculation. Rules that count days with it have to give
     * the same after the record was closed and opened again.
     */
    fun dateIn(text: String): Date? =
        if (text.length >= DAY_LENGTH && LOOKS_LIKE_A_DATE.matches(text)) DateUtils.parseDateTime(text) else null

    /** The number that [text] is. Java would take `1d`, `1f` and `0x1p1` for numbers too, which no other platform does. */
    fun numberIn(text: String): Double? {
        val trimmed = text.trim()
        if (trimmed.isEmpty() || trimmed.last() in JAVA_ENDINGS || trimmed.contains('x', ignoreCase = true)) return null
        return trimmed.toDoubleOrNull()
    }

    private fun number(text: String, type: Int): IAnswerData? {
        val number = numberIn(text) ?: return null
        val fits = type != Constants.DATATYPE_INTEGER || number == number.toInt().toDouble()
        return when {
            !fits -> null
            text(number) == text -> IAnswerData.wrapData(number, type)
            else -> WrittenNumber(number, text)
        }
    }
}

/** A value that is kept in the words it was given in, because the engine could not give them back. */
private interface AsWritten {
    val text: String
}

/** A date and time with the offset it was written with. */
private class WrittenMoment(date: Date, override val text: String) :
    DateTimeData(date),
    AsWritten {
    override fun clone(): IAnswerData = WrittenMoment(value as Date, text)
}

/** `12.50` in a record from elsewhere. */
private class WrittenNumber(number: Double, override val text: String) :
    DecimalData(number),
    AsWritten {
    override fun clone(): IAnswerData = WrittenNumber(value as Double, text)
}
