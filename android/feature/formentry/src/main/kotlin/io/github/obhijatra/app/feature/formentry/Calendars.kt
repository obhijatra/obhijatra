// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import android.content.Context
import android.icu.text.DateFormatSymbols
import android.icu.util.Calendar
import android.icu.util.TimeZone
import android.icu.util.ULocale
import androidx.compose.ui.semantics.getOrNull
import io.github.obhijatra.app.core.strings.DateStyle
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.engine.api.Appearance
import io.github.obhijatra.app.engine.api.CalendarKind
import io.github.obhijatra.app.engine.api.DateStyle as AskedDate
import java.time.LocalDate
import java.time.Year
import java.util.Locale

/** A day as a calendar counts it. [month] is 1 for the first one of the year. */
internal data class CalendarDay(val year: Int, val month: Int, val day: Int)

internal data class CalendarMonth(val name: String, val days: Int)

/** A way of counting days. Records always hold the ordinary date; a calendar is only a way to write and read it. */
internal interface DayCount {
    fun of(day: LocalDate): CalendarDay

    /** Null when there is no such day. */
    fun dayOf(at: CalendarDay): LocalDate?

    fun monthsOf(year: Int): List<CalendarMonth>
}

/**
 * The calendar that a question asks for; null for the ordinary one. The Bangla one has no word in XLSForm, so
 * "bangla" is ours. Those that are [isUnknown] give the ordinary one, and the question says so.
 */
internal fun Context.dayCountOf(appearance: Appearance): DayCount? {
    if (appearance.others.any { it.equals("bangla", ignoreCase = true) }) return BanglaCount { monthName(it) }
    val name = when (appearance.calendar) {
        CalendarKind.ETHIOPIAN -> "ethiopic"
        CalendarKind.COPTIC -> "coptic"
        CalendarKind.ISLAMIC -> "islamic-civil"
        CalendarKind.PERSIAN -> "persian"
        CalendarKind.BUDDHIST -> "buddhist"
        CalendarKind.BIKRAM_SAMBAT, CalendarKind.MYANMAR, null -> return null
    }
    return IcuCount(name, resources.configuration.locales[0])
}

/** The calendars of Nepal and Myanmar go by tables that are not here yet. */
internal fun isUnknown(calendar: CalendarKind?): Boolean =
    calendar == CalendarKind.BIKRAM_SAMBAT || calendar == CalendarKind.MYANMAR

/** The ordinary calendar, for questions that ask for a date in parts. */
internal fun Context.ordinaryCount(): DayCount = IcuCount("gregorian", resources.configuration.locales[0])

private fun Context.monthName(month: Int): String = words(BANGLA_MONTHS[month - 1])

/** How much of a date a question asks for. */
internal enum class DayParts { DAY, MONTH, YEAR }

internal fun partsOf(appearance: Appearance): DayParts = when (appearance.date) {
    AskedDate.YEAR -> DayParts.YEAR
    AskedDate.MONTH_YEAR -> DayParts.MONTH
    else -> DayParts.DAY
}

/** A calendar that Android knows. */
private class IcuCount(name: String, language: Locale) : DayCount {
    private val locale = ULocale.forLocale(language).setKeywordValue("calendar", name)
    private val calendar = Calendar.getInstance(TimeZone.GMT_ZONE, locale)
    private val names = DateFormatSymbols(calendar, locale).getMonths(
        DateFormatSymbols.STANDALONE,
        DateFormatSymbols.WIDE
    )

    override fun of(day: LocalDate): CalendarDay {
        calendar.timeInMillis = day.toEpochDay() * DAY
        val month = calendar.get(Calendar.MONTH) + 1
        return CalendarDay(calendar.get(Calendar.YEAR), month, calendar.get(Calendar.DAY_OF_MONTH))
    }

    override fun dayOf(at: CalendarDay): LocalDate? {
        if (at.year < 1 || at.month !in 1..monthsIn(at.year) || at.day !in 1..daysIn(at.year, at.month)) return null
        begin(at.year, at.month)
        return LocalDate.ofEpochDay(Math.floorDiv(calendar.timeInMillis, DAY) + at.day - 1)
    }

    override fun monthsOf(year: Int): List<CalendarMonth> =
        List(monthsIn(year)) { CalendarMonth(names[it], daysIn(year, it + 1)) }

    private fun monthsIn(year: Int): Int {
        begin(year, 1)
        return calendar.getActualMaximum(Calendar.MONTH) + 1
    }

    private fun daysIn(year: Int, month: Int): Int {
        begin(year, month)
        return calendar.getActualMaximum(Calendar.DAY_OF_MONTH)
    }

    private fun begin(year: Int, month: Int) {
        calendar.clear()
        calendar.set(Calendar.YEAR, year)
        calendar.set(Calendar.MONTH, month - 1)
        calendar.set(Calendar.DAY_OF_MONTH, 1)
        calendar.timeInMillis
    }

    private companion object {
        const val DAY = 86_400_000L
    }
}

/**
 * The calendar of Bangladesh: every year begins on 14 April. Since 1426 (2019) the first six months have 31 days;
 * before that the first five had.
 */
internal class BanglaCount(private val nameOf: (Int) -> String) : DayCount {
    override fun of(day: LocalDate): CalendarDay {
        val year = day.year - if (day < startOf(day.year - AHEAD)) AHEAD + 1 else AHEAD
        var left = (day.toEpochDay() - startOf(year).toEpochDay()).toInt()
        lengthsOf(year).forEachIndexed { i, days ->
            if (left < days) return CalendarDay(year, i + 1, left + 1)
            left -= days
        }
        error("A year of the Bangla calendar has as many days as an ordinary one")
    }

    override fun dayOf(at: CalendarDay): LocalDate? {
        if (at.year < 1) return null
        val lengths = lengthsOf(at.year)
        if (at.day !in 1..(lengths.getOrNull(at.month - 1) ?: 0)) return null
        return startOf(at.year).plusDays(lengths.take(at.month - 1).sum() + at.day - 1L)
    }

    override fun monthsOf(year: Int): List<CalendarMonth> =
        lengthsOf(year).mapIndexed { i, days -> CalendarMonth(nameOf(i + 1), days) }

    private fun startOf(year: Int) = LocalDate.of(year + AHEAD, 4, 14)

    private fun lengthsOf(year: Int): List<Int> {
        val leap = if (Year.isLeap(year + AHEAD + 1L)) 1 else 0
        return if (year >= REFORM) {
            listOf(31, 31, 31, 31, 31, 31, 30, 30, 30, 30, 29 + leap, 30)
        } else {
            listOf(31, 31, 31, 31, 31, 30, 30, 30, 30, 30, 30 + leap, 30)
        }
    }

    private companion object {
        const val AHEAD = 593
        const val REFORM = 1426
    }
}

private val BANGLA_MONTHS = listOf(
    R.string.fill_month_bangla_1, R.string.fill_month_bangla_2, R.string.fill_month_bangla_3,
    R.string.fill_month_bangla_4, R.string.fill_month_bangla_5, R.string.fill_month_bangla_6,
    R.string.fill_month_bangla_7, R.string.fill_month_bangla_8, R.string.fill_month_bangla_9,
    R.string.fill_month_bangla_10, R.string.fill_month_bangla_11, R.string.fill_month_bangla_12
)

/** A recorded date as its question asked for it: "February 2024", or "16 Falgun 1430 (29 February 2024)". */
internal fun Context.said(day: LocalDate, appearance: Appearance): String {
    val parts = partsOf(appearance)
    dayCountOf(appearance)?.let { count ->
        val own = count.of(day)
        val month = count.monthsOf(own.year)[own.month - 1].name
        val said = when (parts) {
            DayParts.DAY -> "${own.day} $month ${own.year}"
            DayParts.MONTH -> "$month ${own.year}"
            DayParts.YEAR -> "${own.year}"
        }
        return "${formats.digits(said)} (${formats.date(day)})"
    }
    return when (parts) {
        DayParts.DAY -> formats.date(day)
        DayParts.MONTH -> formats.date(day, DateStyle.MONTH)
        DayParts.YEAR -> formats.digits("${day.year}")
    }
}
