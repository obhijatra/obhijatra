// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import io.github.obhijatra.app.engine.api.Appearance
import io.github.obhijatra.app.engine.api.CalendarKind
import io.github.obhijatra.app.engine.api.DateStyle
import java.time.LocalDate
import org.junit.Assert.assertEquals
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36])
class CalendarsTest {
    private val context = RuntimeEnvironment.getApplication()

    private fun countOf(kind: CalendarKind) = context.dayCountOf(Appearance(calendar = kind))!!

    @Test
    fun `days of other calendars are the days that people there know`() {
        val day = LocalDate.of(2024, 2, 29)
        assertEquals(CalendarDay(2016, 6, 21), countOf(CalendarKind.ETHIOPIAN).of(day))
        assertEquals(CalendarDay(1740, 6, 21), countOf(CalendarKind.COPTIC).of(day))
        assertEquals(CalendarDay(1445, 8, 19), countOf(CalendarKind.ISLAMIC).of(day))
        assertEquals(CalendarDay(1402, 12, 10), countOf(CalendarKind.PERSIAN).of(day))
        assertEquals(CalendarDay(2567, 2, 29), countOf(CalendarKind.BUDDHIST).of(day))
        assertEquals(CalendarDay(1430, 11, 16), BanglaCount { "" }.of(day))
    }

    @Test
    fun `every day comes back as itself`() {
        val counts = CalendarKind.entries.mapNotNull { context.dayCountOf(Appearance(calendar = it)) } +
            BanglaCount { "" } + context.ordinaryCount()
        assertEquals(7, counts.size)
        for (count in counts) {
            var day = LocalDate.of(2018, 1, 1)
            while (day.year < 2025) {
                assertEquals(day, count.dayOf(count.of(day)))
                day = day.plusDays(1)
            }
        }
    }

    @Test
    fun `days that do not exist are refused`() {
        val ordinary = context.ordinaryCount()
        assertEquals(null, ordinary.dayOf(CalendarDay(2023, 2, 29)))
        assertEquals(LocalDate.of(2024, 2, 29), ordinary.dayOf(CalendarDay(2024, 2, 29)))
        assertEquals(null, ordinary.dayOf(CalendarDay(2023, 13, 1)))
        assertEquals(13, countOf(CalendarKind.ETHIOPIAN).monthsOf(2016).size)
        assertEquals(null, countOf(CalendarKind.ETHIOPIAN).dayOf(CalendarDay(2016, 13, 6)))
        assertEquals("February", ordinary.monthsOf(2024)[1].name)
    }

    @Test
    fun `a date is said as its question asked for it`() {
        val day = LocalDate.of(2024, 2, 29)
        assertEquals("16 Falgun 1430 (29 February 2024)", context.said(day, Appearance(others = listOf("bangla"))))
        assertEquals("February 2024", context.said(day, Appearance(date = DateStyle.MONTH_YEAR)))
        assertEquals("2024", context.said(day, Appearance(date = DateStyle.YEAR)))
        assertEquals("29 February 2024", context.said(day, Appearance()))
    }
}
