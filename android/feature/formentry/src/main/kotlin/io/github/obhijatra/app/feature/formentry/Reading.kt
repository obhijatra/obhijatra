// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.annotation.StringRes
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.text.composed
import io.github.obhijatra.app.core.text.withDotsApart
import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.GeoPoint
import java.math.BigDecimal
import java.time.DateTimeException
import java.time.LocalDate
import java.time.LocalTime

// What people type, read the way they mean it. Nothing here runs while someone is still typing.

/** What a typed text means. */
internal sealed interface Reading {
    /** Null when nothing was typed. */
    data class Read(val answer: Answer?) : Reading

    /** It is no answer; [words] tell the person how to put it right. */
    data class Wrong(@param:StringRes val words: Int) : Reading
}

/** ০-৯, ٠-٩ and ۰-۹ as 0-9; everything else stays. */
internal fun plainDigits(text: String): String = String(
    CharArray(text.length) {
        when (val c = text[it]) {
            in '০'..'৯' -> '0' + (c - '০')
            in '\u0660'..'\u0669' -> '0' + (c - '\u0660')
            in '\u06F0'..'\u06F9' -> '0' + (c - '\u06F0')
            else -> c
        }
    }
)

private val NUMBER = Regex("""(-?)([\d,\s]*)(?:\.(\d*))?""")

/** Thousands as in 1,234,567 or as in 12,34,567. */
private val GROUPED = Regex("""\d{1,3}(?:,\d{3})+|\d{1,2}(?:,\d{2})*,\d{3}""")

/** The most digits of a whole number, as in ODK Collect. */
private const val WHOLE_DIGITS = 9

/** More than these cannot be kept exactly. */
private const val DECIMAL_DIGITS = 15

/** A number in any digits, with or without thousands: `12`, `১,২৩,৪৫৬`, `-3.5`. */
internal fun readNumber(text: String, whole: Boolean): Reading {
    val s = plainDigits(composed(text)).trim()
        .replace('\u2212', '-').replace('\u2013', '-').replace('\u066B', '.').replace('\u066C', ',')
    if (s.isEmpty()) return Reading.Read(null)
    val parts = NUMBER.matchEntire(s)
    if (parts == null || s.none { it in '0'..'9' }) return Reading.Wrong(R.string.fill_number_letters)
    val (sign, front) = parts.destructured
    val fraction = parts.groups[3]?.value
    val marks = front.filterNot { it in '0'..'9' }.toSet()
    if (marks.size > 1 || (marks.size == 1 && !GROUPED.matches(front.replace(marks.first(), ',')))) {
        return Reading.Wrong(R.string.fill_number_commas)
    }
    val digits = front.filter { it in '0'..'9' }.trimStart('0').ifEmpty { "0" }
    if (whole) {
        if (fraction != null) return Reading.Wrong(R.string.fill_number_whole)
        if (digits.length > WHOLE_DIGITS) return Reading.Wrong(R.string.fill_number_long)
    } else if ((digits + fraction.orEmpty()).trimStart('0').length > DECIMAL_DIGITS) {
        return Reading.Wrong(R.string.fill_number_long_decimal)
    }
    val value = "$sign$digits.${fraction.orEmpty().ifEmpty { "0" }}".toDouble()
    return Reading.Read(Answer.Number(if (value == 0.0) 0.0 else value))
}

/** A number as it is typed: never `1.0E7` and never `5.0`. */
internal fun plainNumber(value: Double): String =
    BigDecimal.valueOf(value).stripTrailingZeros().let { if (it.signum() == 0) "0" else it.toPlainString() }

private val AFTERNOON = Regex("""p\.?m?\.?|বিকাল|বিকেল|দুপুর|সন্ধ্যা|রাত""", RegexOption.IGNORE_CASE)
private val MORNING = Regex("""a\.?m?\.?|সকাল|ভোর""", RegexOption.IGNORE_CASE)
private val WORD = Regex("""\p{L}[\p{L}\p{M}.]*""")
private val CLOCK = Regex("""(\d{1,2})(?:\s*[:.]\s*(\d{2})(?:[:.]\d{2})?)?""")
private val CLOCK_RUN = Regex("""(\d{1,2})(\d{2})""")

/** 14:05, 14.05, 1405, 2:05 pm, ২:০৫, বিকাল ২:০৫. */
internal fun readTime(text: String): Reading {
    if (text.isBlank()) return Reading.Read(null)
    val time = timeIn(text) ?: return Reading.Wrong(R.string.fill_time_unclear)
    return Reading.Read(Answer.Time("$time:00"))
}

/** The time that [text] says, or null when it says none. */
internal fun timeIn(text: String): LocalTime? {
    val s = plainDigits(composed(text)).trim()
    val word = WORD.find(s)?.value.orEmpty()
    val clock = s.replace(word, "").trim()
    val found = CLOCK.matchEntire(clock) ?: CLOCK_RUN.matchEntire(clock) ?: return null
    val afternoon = AFTERNOON.matches(word)
    val morning = MORNING.matches(word)
    if (word.isNotEmpty() && !afternoon && !morning) return null
    var hours = found.groupValues[1].toInt()
    val minutes = found.groupValues[2].ifEmpty { "0" }.toInt()
    if (word.isNotEmpty() && hours !in 1..12) return null
    if (morning && hours == 12) hours = 0
    // "রাত ১২টা" is midnight, and "রাত ১টা" is already the next day.
    if (word == "রাত") {
        hours = if (hours == 12) {
            0
        } else if (hours < 4) {
            hours
        } else {
            hours + 12
        }
    } else if (afternoon && hours < 12) {
        hours += 12
    }
    return if (hours > 23 || minutes > 59) null else LocalTime.of(hours, minutes)
}

private val DAY_RUN = Regex("""(\d{2})(\d{2})(\d{4}|\d{2})""")
private val DAY_ISO = Regex("""(\d{4})[-/.](\d{1,2})[-/.](\d{1,2})""")
private val DAY = Regex("""(\d{1,2})[\s/.,-]+(\d{1,2}|[^\d\s/.,-]+)[\s/.,-]+(\d{2}|\d{4})""")
private val ENGLISH_MONTHS = (
    "january february march april may june july august september october november december"
    ).split(' ')

/**
 * A day in any common way of writing, the day before the month: 26/12/2026, 26-12-26, 26 Dec 2026,
 * ২৬ ডিসেম্বর ২০২৬, 2026-12-26; also 26122026, because number keyboards have no stroke. Null when it is none.
 *
 * @param months the names of the months in the language on the screen.
 */
internal fun readDay(text: String, months: List<String> = emptyList(), today: LocalDate = LocalDate.now()): LocalDate? {
    val s = plainDigits(composed(text)).trim().lowercase()
    DAY_ISO.matchEntire(s)?.destructured?.let { (y, m, d) -> return dayOf(y.toInt(), m.toInt(), d.toInt()) }
    val (d, m, y) = (DAY_RUN.matchEntire(s) ?: DAY.matchEntire(s))?.destructured ?: return null
    val month = m.toIntOrNull() ?: monthNamed(m, months)
    return dayOf(if (y.length == 2) century(y.toInt(), today.year) else y.toInt(), month, d.toInt())
}

internal fun dayOf(year: Int, month: Int, day: Int): LocalDate? = try {
    if (year < 1) null else LocalDate.of(year, month, day)
} catch (_: DateTimeException) {
    null
}

private fun monthNamed(name: String, months: List<String>): Int {
    if (name.length < 2) return 0
    val own = months.indexOfFirst { composed(it).lowercase().startsWith(name) }
    return (if (own >= 0) own else ENGLISH_MONTHS.indexOfFirst { it.startsWith(name) }) + 1
}

/** 65 is 1965 and 27 is 2027: dates of birth reach back further than plans reach ahead. */
private fun century(yy: Int, now: Int): Int {
    val year = now / 100 * 100 + yy
    return if (year > now + 20) year - 100 else year
}

/** One of the two coordinates of a place. */
internal enum class Axis(val limit: Int, val letters: String, @param:StringRes val wrong: Int) {
    LATITUDE(90, "NS", R.string.fill_latitude_wrong),
    LONGITUDE(180, "EW", R.string.fill_longitude_wrong)
}

private val DEGREES = Regex("""([+-]?)(\d{1,3}(?:\.\d+)?)\s*°?\s*([NSEW]?)""")

/** One coordinate as it was typed, in any digits, or with a letter: `23.81`, `২৩.৮১`, `90.41 W`. Null: no such. */
internal fun degreesIn(text: String, axis: Axis): Double? {
    val s = plainDigits(text).trim().uppercase().trimEnd('°', ',', ' ').replace('\u2212', '-').replace(',', '.')
    val (sign, digits, letter) = DEGREES.matchEntire(s)?.destructured ?: return null
    val size = digits.toDouble()
    if (size > axis.limit || letter !in axis.letters) return null
    return if (sign == "-" || letter == "S" || letter == "W") -size else size
}

/** Latitude and longitude from two fields; the first may hold both, as maps and messages give them. */
internal fun readPlace(first: String, second: String): Reading {
    if (first.isBlank() && second.isBlank()) return Reading.Read(null)
    if (second.isBlank()) pairIn(first)?.let { return Reading.Read(Answer.Place(it)) }
    if (first.isNotBlank() && degreesIn(first, Axis.LATITUDE) == null) return Reading.Wrong(Axis.LATITUDE.wrong)
    if (second.isNotBlank() && degreesIn(second, Axis.LONGITUDE) == null) return Reading.Wrong(Axis.LONGITUDE.wrong)
    val latitude = degreesIn(first, Axis.LATITUDE) ?: return Reading.Wrong(R.string.fill_place_half)
    val longitude = degreesIn(second, Axis.LONGITUDE) ?: return Reading.Wrong(R.string.fill_place_half)
    return Reading.Read(Answer.Place(GeoPoint(latitude, longitude)))
}

/** `23.8103, 90.4125` in one go. */
internal fun pairIn(text: String): GeoPoint? {
    val parts = plainDigits(text).trim().split(Regex("""\s*[,;]\s*|\s+"""))
    if (parts.size != 2) return null
    val latitude = degreesIn(parts[0], Axis.LATITUDE) ?: return null
    return GeoPoint(latitude, degreesIn(parts[1], Axis.LONGITUDE) ?: return null)
}

private val JOINERS = Regex("[\u200B-\u200D\uFEFF]")
private val SPACES = Regex("""\s+""")

/**
 * For looking something up: the same letters whatever way they were typed. Bangla য় and ড় can be typed in two
 * ways, and ড finds ড় as well; joiners are invisible, and ১২ is 12.
 */
internal fun forSearch(text: String): String = plainDigits(withDotsApart(text)).replace(JOINERS, "").lowercase()

/** Those of [items] whose text has every word of the [query], in their own order. [textOf] is made [forSearch]. */
internal fun <T> found(items: List<T>, query: String, textOf: (T) -> String): List<T> {
    val words = forSearch(query).split(SPACES).filter(String::isNotEmpty)
    return if (words.isEmpty()) {
        items
    } else {
        items.filter { item ->
            textOf(item).let { text -> words.all(text::contains) }
        }
    }
}
