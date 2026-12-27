// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.javarosa.SmallForm.bind
import io.github.obhijatra.app.engine.javarosa.SmallForm.input
import java.util.TimeZone
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Test

/** Days are added to a date by the calendar of the phone, wherever it is and at any hour. */
class CalendarDatesTest {
    private val zoneBefore = TimeZone.getDefault()

    @After
    fun giveBackTheZone() = TimeZone.setDefault(zoneBefore)

    private val form = SmallForm.xml(
        "<day/><at/><later/><field/><words/><half/><same/>",
        input("day") + input("at"),
        bind("day", "type=\"date\"") + bind("at", "type=\"dateTime\"") +
            bind("later", "type=\"string\" calculate=\"date(decimal-date-time(/data/day) + 30)\"") +
            bind("field", "type=\"date\" calculate=\"decimal-date-time(/data/day) + 30\"") +
            bind(
                "words",
                "type=\"string\" calculate=\"format-date(date(decimal-date-time(/data/day) + 30), '%e/%n/%Y')\""
            ) +
            bind("half", "type=\"string\" calculate=\"date(decimal-date-time(/data/at) + 0.5)\"") +
            bind("same", "type=\"string\" calculate=\"date(decimal-date-time(/data/at))\"")
    )

    private suspend fun recordOf(day: String?, at: String?): String {
        val session = SmallForm.load(form).open()
        if (day != null) session.answer("/data/day", Answer.Date(day))
        if (at != null) session.answer("/data/at", Answer.DateTime(at))
        return session.use { it.finished().xml }
    }

    private suspend fun fields(day: String?, at: String?): List<String> {
        val xml = recordOf(day, at)
        return listOf("later", "field", "words", "half", "same").map { name ->
            if ("<$name/>" in xml) "" else xml.substringAfter("<$name>").substringBefore("</$name>")
        }
    }

    @Test
    fun eastAndWestOfGreenwichAndWhenTheClocksChange() = runBlocking<Unit> {
        for (zone in listOf("Asia/Dhaka", "Europe/London", "America/New_York", "Pacific/Auckland")) {
            TimeZone.setDefault(TimeZone.getTimeZone(zone))
            assertEquals(zone, listOf("2026-04-09", "2026-04-09", "9/4/2026"), fields("2026-03-10", null).take(3))
            assertEquals(zone, listOf("2026-11-14", "2026-11-14", "14/11/2026"), fields("2026-10-15", null).take(3))
        }
    }

    /** The day is written out already within the rule, from the moment at which it begins here. */
    @Test
    fun aDateThatIsWrittenOutInAnotherWayStaysTheSame() = runBlocking<Unit> {
        val shown = "format-date(decimal-date-time(/data/day) + 7, '%Y-%m-%d')"
        val form = SmallForm.xml(
            "<day/><field/><inside/><at/>",
            input("day"),
            bind("day", "type=\"date\"") + bind("field", "type=\"date\" calculate=\"$shown\"") +
                bind("inside", "type=\"string\" calculate=\"date($shown)\"") +
                bind("at", "type=\"date\" calculate=\"${shown.replace("format-date", "format-date-time")}\"")
        )
        for (zone in listOf("Asia/Dhaka", "Europe/London", "America/New_York", "Pacific/Auckland")) {
            TimeZone.setDefault(TimeZone.getTimeZone(zone))
            SmallForm.load(form).open().use { session ->
                session.answer("/data/day", Answer.Date("2026-12-26"))
                val xml = session.finished().xml
                for (name in listOf("field", "inside", "at")) {
                    assertEquals("$zone $name", "2027-01-02", xml.substringAfter("<$name>").substringBefore("</"))
                }
            }
        }
    }

    @Test
    fun beforeTheYearThatDaysAreCountedFrom() = runBlocking<Unit> {
        for (zone in listOf("Asia/Dhaka", "Europe/London", "America/New_York")) {
            TimeZone.setDefault(TimeZone.getTimeZone(zone))
            assertEquals(zone, listOf("1950-01-30", "1950-01-30", "30/1/1950"), fields("1949-12-31", null).take(3))
            assertEquals(zone, listOf("1970-01-14", "1970-01-14", "14/1/1970"), fields("1969-12-15", null).take(3))
        }
    }

    @Test
    fun anHourOfTheDayCountsAsOnTheClockHere() = runBlocking<Unit> {
        TimeZone.setDefault(TimeZone.getTimeZone("Asia/Dhaka"))
        assertEquals(listOf("2026-12-26", "2026-12-26"), fields(null, "2026-12-26T02:00:00.000+06:00").drop(3))
        assertEquals(listOf("2026-12-27", "2026-12-26"), fields(null, "2026-12-26T23:30:00.000+06:00").drop(3))
        TimeZone.setDefault(TimeZone.getTimeZone("America/New_York"))
        assertEquals(listOf("2026-12-26", "2026-12-26"), fields(null, "2026-12-26T02:00:00.000-05:00").drop(3))
        assertEquals(listOf("2026-12-27", "2026-12-26"), fields(null, "2026-12-26T23:30:00.000-05:00").drop(3))
    }

    @Test
    fun withoutAnAnswerThereIsNoDate() = runBlocking<Unit> {
        assertEquals(List(5) { "" }, fields(null, null))
    }
}
