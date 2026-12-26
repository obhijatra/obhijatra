// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.strings

import java.time.LocalDate
import java.time.LocalDateTime
import java.time.LocalTime
import java.time.ZoneId
import java.util.TimeZone
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** The expected texts are those of the website's src/lib/i18n/format.ts, so that both say the same. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36])
class FormatsTest {
    private val english = Formats.of(EN_GB)
    private val bangla = Formats.of(BN_BD)
    private val plain = Formats.of(BN_BD_PLAIN_DIGITS)
    private val usualZone = TimeZone.getDefault()

    @Before
    fun inDhaka() = zone("Asia/Dhaka")

    @After
    fun backHome() = TimeZone.setDefault(usualZone)

    @Test
    fun `numbers have the digits and commas of the language`() {
        assertEquals("1,234,567.5", english.number(1_234_567.5))
        assertEquals("১২,৩৪,৫৬৭.৫", bangla.number(1_234_567.5))
        assertEquals("12,34,567.5", plain.number(1_234_567.5))
        assertEquals("0.123", english.number(0.12345))
        assertEquals("-৩", bangla.number(-3))
    }

    @Test
    fun `shares are whole per cent`() {
        assertEquals("43%", english.percent(0.426))
        assertEquals("৪৩%", bangla.percent(0.426))
    }

    @Test
    fun `dates are written in each style without commas`() {
        val day = LocalDate.of(2026, 12, 26)
        assertEquals(
            listOf("26 December 2026", "26 Dec 2026", "26 Dec", "December 2026", "Saturday 26 December 2026"),
            DateStyle.entries.map { english.date(day, it) }
        )
        assertEquals(
            listOf("২৬ ডিসেম্বর ২০২৬", "২৬ ডিসে ২০২৬", "২৬ ডিসে", "ডিসেম্বর ২০২৬", "শনিবার ২৬ ডিসেম্বর ২০২৬"),
            DateStyle.entries.map { bangla.date(day, it) }
        )
        assertEquals("26 ডিসেম্বর 2026", plain.date(day))
    }

    @Test
    fun `a moment is shown in the phone's time zone, also after a journey`() {
        val moment = at("2026-12-26T23:30")
        assertEquals("26 December 2026, 23:30", english.dateTime(moment))
        assertEquals("২৬ ডিসে, ২৩:৩০", bangla.dateTime(moment, DateStyle.DAY))
        zone("Asia/Tokyo")
        assertEquals("27 December 2026, 02:30", english.dateTime(moment))
        assertEquals("০৯:০৫", bangla.time(LocalTime.of(9, 5)))
    }

    @Test
    fun `how long ago is said as people say it`() {
        val now = at("2026-12-26T10:00")
        val said = mapOf(
            "2026-12-26T09:59:30" to ("now" to "এখন"),
            "2026-12-26T09:55" to ("5 minutes ago" to "৫ মিনিট আগে"),
            "2026-12-26T09:59:10" to ("1 minute ago" to "১ মিনিট আগে"),
            "2026-12-26T09:00" to ("1 hour ago" to "১ ঘণ্টা আগে"),
            "2026-12-26T05:00" to ("5 hours ago" to "৫ ঘণ্টা আগে"),
            "2026-12-25T23:50" to ("yesterday" to "গতকাল"),
            "2026-12-20T11:00" to ("6 days ago" to "৬ দিন আগে"),
            "2026-12-19T11:00" to ("19 Dec 2026" to "১৯ ডিসে ২০২৬"),
            "2026-12-27T18:00" to ("tomorrow" to "আগামীকাল")
        )
        for ((moment, words) in said) {
            assertEquals(words.first, english.ago(at(moment), now))
            assertEquals(words.second, bangla.ago(at(moment), now))
        }
    }

    @Test
    fun `sizes of files are counted in thousands`() {
        assertEquals("640 bytes", english.bytes(640))
        assertEquals("84 kB", english.bytes(84_321))
        assertEquals("1 MB", english.bytes(999_990))
        assertEquals("12.3 MB", english.bytes(12_300_000))
        assertEquals("1.5 GB", english.bytes(1_500_000_000))
        assertEquals("৬৪০ বাইট", bangla.bytes(640))
        assertEquals("১২.৩ MB", bangla.bytes(12_300_000))
    }

    @Test
    fun `time that runs looks like a clock`() {
        assertEquals("0:05", english.clock(5_900))
        assertEquals("12:30", english.clock(750_000))
        assertEquals("1:02:03", english.clock(3_723_000))
        assertEquals("০:০৫", bangla.clock(5_000))
        assertEquals("0:00", english.clock(-1))
    }

    @Test
    fun `lists end with the word for and`() {
        assertEquals("rice, lentils and oil", english.list(listOf("rice", "lentils", "oil")))
        assertEquals("চাল এবং ডাল", bangla.list(listOf("চাল", "ডাল")))
        assertEquals("", english.list(emptyList()))
    }

    @Test
    fun `digits change both ways and nothing else does`() {
        assertEquals("২৬/১২/২০২৬ HH", bangla.digits("26/12/2026 HH"))
        assertEquals("26/12/2026", plain.digits("26/12/2026"))
        assertEquals("-12.5 খানা", Formats.plainDigits("-১২.৫ খানা"))
    }

    private fun zone(id: String) = TimeZone.setDefault(TimeZone.getTimeZone(id))

    private fun at(local: String): Long =
        LocalDateTime.parse(local).atZone(ZoneId.of("Asia/Dhaka")).toInstant().toEpochMilli()
}
