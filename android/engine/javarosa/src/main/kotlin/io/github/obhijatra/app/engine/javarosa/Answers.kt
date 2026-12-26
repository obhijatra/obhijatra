// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.GeoPoint
import io.github.obhijatra.app.engine.api.QuestionType
import io.github.obhijatra.app.engine.api.RangeSettings
import java.math.BigDecimal
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.LocalTime
import java.time.ZoneId
import java.time.ZoneOffset
import java.time.format.DateTimeParseException

/** Why an answer cannot be kept, in a few plain words. The session adds the name of the question. */
internal class Refused(message: String) : Exception(message)

/** Between answers as the screens have them and texts as the record holds them. */
internal object Answers {
    private const val ACKNOWLEDGED = "OK"
    private const val MOST_LATITUDE = 90.0
    private const val MOST_LONGITUDE = 180.0
    private const val NEAR_A_STEP = 1e-6
    private const val LEAST_OF_SHAPE = 4
    private val DATE = Regex("""\d{4}-\d{2}-\d{2}""")
    private val TIME = Regex("""((?:[01]\d|2[0-3]):[0-5]\d)(:[0-5]\d)?(?:\.\d+)?""")
    private val DATE_TIME = Regex("""([^T]+)T(\d{2}:\d{2}(?::\d{2})?)(\.\d{1,3})?\d*(Z|[+-]\d{2}:\d{2})?""")
    private val SPACES = Regex("""\s+""")

    /** [choices] are asked for only when the type needs them. @throws Refused when the answer does not fit. */
    fun encode(type: QuestionType, answer: Answer, scale: RangeSettings?, choices: () -> Collection<String>): String =
        when (answer) {
            is Answer.Text -> fitting(answer, type, QuestionType.TEXT, QuestionType.BARCODE).let { Xml.clean(it.text) }

            is Answer.Number -> number(answer.value, type, scale)

            is Answer.Date -> fitting(answer, type, QuestionType.DATE).let { date(it.iso) }

            is Answer.Time -> fitting(answer, type, QuestionType.TIME).let { time(it.iso) }

            is Answer.DateTime -> fitting(answer, type, QuestionType.DATETIME).let { dateTime(it.iso) }

            is Answer.One -> fitting(answer, type, QuestionType.SELECT_ONE).let { some(listOf(it.value), choices()) }

            is Answer.Several -> when (type) {
                QuestionType.RANK -> ranked(answer.values, choices())
                else -> fitting(answer, type, QuestionType.SELECT_MULTIPLE).let { some(it.values, choices()) }
            }

            is Answer.Place -> fitting(answer, type, QuestionType.GEOPOINT).let { place(it.point) }

            is Answer.Places -> when (type) {
                QuestionType.GEOTRACE -> trace(answer.points)
                else -> fitting(answer, type, QuestionType.GEOSHAPE).let { shape(it.points) }
            }

            is Answer.File -> fitting(answer, type, *FILES).file.name

            Answer.Acknowledged -> fitting(answer, type, QuestionType.ACKNOWLEDGE).let { ACKNOWLEDGED }
        }

    private val FILES = arrayOf(QuestionType.IMAGE, QuestionType.AUDIO, QuestionType.VIDEO, QuestionType.FILE)

    private fun <T : Answer> fitting(answer: T, type: QuestionType, vararg wanted: QuestionType): T =
        if (type in wanted) answer else throw Refused("the question takes another kind of answer")

    private fun number(value: Double, type: QuestionType, scale: RangeSettings?): String {
        if (value.isNaN() || value.isInfinite()) throw Refused("it is not a number")
        return when (type) {
            QuestionType.INTEGER -> whole(value)
            QuestionType.DECIMAL -> Values.text(value)
            QuestionType.RANGE -> onScale(value, scale)
            else -> throw Refused("the question takes another kind of answer")
        }
    }

    private fun whole(value: Double): String {
        if (value != Math.rint(value)) throw Refused("it is not a whole number")
        if (value < Int.MIN_VALUE || value > Int.MAX_VALUE) throw Refused("the number has too many digits")
        return value.toInt().toString()
    }

    private fun onScale(value: Double, scale: RangeSettings?): String {
        if (scale == null) return Values.text(value)
        if (value < minOf(scale.start, scale.end) || value > maxOf(scale.start, scale.end)) {
            throw Refused("it is off the scale")
        }
        val steps = (value - scale.start) / scale.step
        if (Math.abs(steps - Math.rint(steps)) > NEAR_A_STEP) throw Refused("it is between two steps of the scale")
        val decimals = maxOf(decimalsOf(scale.start), decimalsOf(scale.step))
        return Values.text(BigDecimal(value).setScale(decimals, java.math.RoundingMode.HALF_UP).toDouble())
    }

    private fun decimalsOf(number: Double): Int = Values.text(number).substringAfter('.', "").length

    private fun date(text: String): String {
        val isDate = DATE.matches(text) && parsed { LocalDate.parse(text) } != null
        if (!isDate) throw Refused("it is not a date such as 2026-12-26")
        return text
    }

    private fun time(text: String): String {
        val match = TIME.matchEntire(text) ?: throw Refused("it is not a time such as 14:05")
        val (clock, seconds) = match.destructured
        return clock + seconds.ifEmpty { ":00" }
    }

    private fun dateTime(text: String): String {
        val (day, clock, fraction, offset) = DATE_TIME.matchEntire(text)?.destructured ?: throw Refused(NO_DATE_TIME)
        val date = date(day)
        val time = time(clock)
        return "${date}T$time${fraction.ifEmpty { "." }.padEnd(4, '0')}${offset.ifEmpty { offsetAt(date, time) }}"
    }

    /** `+06:00` for that moment on this phone's clock. */
    private fun offsetAt(date: String, time: String): String {
        val moment = LocalDateTime.of(LocalDate.parse(date), LocalTime.parse(time))
        val offset = moment.atZone(ZoneId.systemDefault()).offset
        return if (offset == ZoneOffset.UTC) "+00:00" else offset.id
    }

    private fun <T> parsed(read: () -> T): T? = try {
        read()
    } catch (_: DateTimeParseException) {
        null
    }

    private fun place(point: GeoPoint): String {
        val isOnMap = Math.abs(point.latitude) <= MOST_LATITUDE && Math.abs(point.longitude) <= MOST_LONGITUDE
        if (!isOnMap) throw Refused("it is not a place on the map")
        val altitude = point.altitude ?: 0.0
        val accuracy = point.accuracy ?: 0.0
        if (altitude.isNaN() || altitude.isInfinite()) throw Refused("the height is not a number")
        if (accuracy.isNaN() || accuracy.isInfinite() || accuracy < 0) throw Refused("the accuracy is not a number")
        return listOf(point.latitude, point.longitude, altitude, accuracy).joinToString(
            " ",
            transform = Values::coordinate
        )
    }

    private fun trace(points: List<GeoPoint>): String {
        if (points.size == 1) throw Refused("a line needs at least two points")
        return points.joinToString(";", transform = ::place)
    }

    private fun shape(points: List<GeoPoint>): String {
        if (points.isEmpty()) return ""
        val first = points.first()
        val last = points.last()
        val isClosed = first.latitude == last.latitude && first.longitude == last.longitude
        val closed = if (isClosed) points else points + first
        if (closed.size < LEAST_OF_SHAPE) throw Refused("a shape needs at least three points")
        return closed.joinToString(";", transform = ::place)
    }

    /** In the order of the list, whatever the order in which they were chosen. */
    private fun some(values: List<String>, choices: Collection<String>): String {
        val wanted = values.toSet()
        val found = choices.filter { it in wanted }.distinct()
        if (found.size != wanted.size) throw Refused("it is not one of the choices")
        return found.joinToString(" ")
    }

    private fun ranked(values: List<String>, choices: Collection<String>): String {
        if (values.isEmpty()) return ""
        val isComplete = values.toSet().size == values.size && values.toSet() == choices.toSet()
        if (!isComplete) throw Refused("every choice must be ranked once")
        return values.joinToString(" ")
    }

    /** What the record holds, as an answer. A text that does not fit the type is no answer. Files are read elsewhere. */
    fun decode(type: QuestionType, text: String): Answer? {
        if (text.isEmpty()) return null
        return when (type) {
            QuestionType.TEXT, QuestionType.BARCODE -> Answer.Text(text)
            QuestionType.INTEGER, QuestionType.DECIMAL, QuestionType.RANGE -> text.toDoubleOrNull()?.let(Answer::Number)
            QuestionType.DATE -> Answer.Date(text)
            QuestionType.TIME -> Answer.Time(text)
            QuestionType.DATETIME -> Answer.DateTime(text)
            QuestionType.SELECT_ONE -> Answer.One(text)
            QuestionType.SELECT_MULTIPLE, QuestionType.RANK -> Answer.Several(valuesIn(text))
            QuestionType.GEOPOINT -> readPlace(text)?.let(Answer::Place)
            QuestionType.GEOTRACE, QuestionType.GEOSHAPE -> Answer.Places(text.split(';').mapNotNull(::readPlace))
            QuestionType.IMAGE, QuestionType.AUDIO, QuestionType.VIDEO, QuestionType.FILE -> null
            QuestionType.ACKNOWLEDGE -> Answer.Acknowledged
        }
    }

    fun valuesIn(text: String): List<String> = text.split(SPACES).filter(String::isNotEmpty)

    private fun readPlace(text: String): GeoPoint? {
        val numbers = text.trim().split(SPACES).map { it.toDoubleOrNull() }
        val latitude = numbers.getOrNull(0) ?: return null
        val longitude = numbers.getOrNull(1) ?: return null
        return GeoPoint(latitude, longitude, numbers.getOrNull(2), numbers.getOrNull(3))
    }

    private const val NO_DATE_TIME = "it is not a date and time such as 2026-12-26T14:05"
}
