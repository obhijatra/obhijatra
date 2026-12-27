// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.GeoPoint
import java.time.LocalDate
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/** The same examples as in the browser app. */
class ReadingTest {
    private fun number(value: Double) = Reading.Read(Answer.Number(value))

    @Test
    fun `whole numbers are read in any digits and with any thousands`() {
        val texts = mapOf(
            "12" to 12, "১২" to 12, "٤٢" to 42, "۴۲" to 42, " 007 " to 7, "-5" to -5, "\u22125" to -5, "-0" to 0,
            "1,234,567" to 1_234_567, "১২,৩৪,৫৬৭" to 1_234_567, "12 345" to 12_345, "999999999" to 999_999_999
        )
        for ((text, value) in texts) assertEquals(text, number(value.toDouble()), readNumber(text, whole = true))
    }

    @Test
    fun `decimal numbers are read`() {
        val texts = mapOf(
            "12.5" to 12.5,
            "১২.৫" to 12.5,
            ".5" to 0.5,
            "5." to 5.0,
            "٣٫٥" to 3.5,
            "1,234.75" to 1234.75,
            "0.000123456789012345" to 0.000123456789012345
        )
        for ((text, value) in texts) assertEquals(text, number(value), readNumber(text, whole = false))
    }

    @Test
    fun `what is wrong with a number is said`() {
        val wrong = listOf(
            Triple("twelve", true, R.string.fill_number_letters),
            Triple("12 kg", true, R.string.fill_number_letters),
            Triple("-", true, R.string.fill_number_letters),
            Triple("1.2.3", false, R.string.fill_number_letters),
            Triple("1e5", false, R.string.fill_number_letters),
            Triple("12.5", true, R.string.fill_number_whole),
            Triple("1000000000", true, R.string.fill_number_long),
            Triple("1234567890.1234567", false, R.string.fill_number_long_decimal),
            // Half of the world writes 12.5 like this, so nobody can tell what was meant.
            Triple("12,5", false, R.string.fill_number_commas),
            Triple("1,2345", true, R.string.fill_number_commas),
            Triple("1,234 567", true, R.string.fill_number_commas)
        )
        for ((text, whole, words) in wrong) assertEquals(text, Reading.Wrong(words), readNumber(text, whole))
    }

    @Test
    fun `nothing typed is no answer`() {
        for (text in listOf("", "   ")) {
            assertEquals(Reading.Read(null), readNumber(text, whole = true))
            assertEquals(Reading.Read(null), readTime(text))
        }
        assertEquals(Reading.Read(null), readPlace("", " "))
    }

    @Test
    fun `numbers are written as people type them`() {
        assertEquals("10000000", plainNumber(1e7))
        assertEquals("-0.5", plainNumber(-0.5))
        assertEquals("5", plainNumber(5.0))
        assertEquals("0", plainNumber(0.0))
        assertEquals("0.000123456789012345", plainNumber(0.000123456789012345))
    }

    @Test
    fun `times are read on either clock and with the words for the time of day`() {
        val texts = mapOf(
            "14:05" to "14:05:00", "১৪:০৫" to "14:05:00", "14.05" to "14:05:00", "1405" to "14:05:00",
            "905" to "09:05:00", "9" to "09:00:00", "2:05 pm" to "14:05:00", "2:05 P.M." to "14:05:00",
            "12:30 am" to "00:30:00", "12:30 pm" to "12:30:00", "বিকাল ২:০৫" to "14:05:00",
            "সকাল ৮:৩০" to "08:30:00", "রাত ১২:১৫" to "00:15:00", "রাত ২" to "02:00:00", "রাত ৯:৩০" to "21:30:00",
            "দুপুর ১২:০০" to "12:00:00"
        )
        for ((text, time) in texts) assertEquals(text, Reading.Read(Answer.Time(time)), readTime(text))
        for (text in listOf("25:00", "12:60", "13 pm", "0 pm", "noonish", "1:2", "24:00")) {
            assertEquals(text, Reading.Wrong(R.string.fill_time_unclear), readTime(text))
        }
    }

    @Test
    fun `days are read in every common way of writing`() {
        val today = LocalDate.of(2026, 12, 26)
        val months = listOf("জানুয়ারি", "ফেব্রুয়ারি", "মার্চ")
        for (text in listOf("26/12/2026", "26-12-26", "২৬.১২.২০২৬", "26122026", "261226", "26 December 2026")) {
            assertEquals(text, today, readDay(text, months, today))
        }
        assertEquals(LocalDate.of(1965, 3, 7), readDay("৭ মার্চ ৬৫", months, today))
        for (text in listOf("31/02/2026", "99999999", "yesterday", "")) assertNull(text, readDay(text, months, today))
    }

    @Test
    fun `coordinates are read with signs, letters or both at once`() {
        val latitudes = mapOf(
            "23.8103" to 23.8103,
            "২৩.৮১০৩" to 23.8103,
            "23,8103" to 23.8103,
            "23.8103° N" to 23.8103,
            "33.9 s" to -33.9
        )
        for ((text, value) in latitudes) assertEquals(text, value, degreesIn(text, Axis.LATITUDE)!!, 0.0)
        assertEquals(-70.5, degreesIn("70.5W", Axis.LONGITUDE)!!, 0.0)
        assertEquals(180.0, degreesIn("180", Axis.LONGITUDE)!!, 0.0)
        for (text in listOf("91", "23.8 E")) assertNull(text, degreesIn(text, Axis.LATITUDE))
        for (text in listOf("181", "east")) assertNull(text, degreesIn(text, Axis.LONGITUDE))

        val place = Reading.Read(Answer.Place(GeoPoint(23.8103, 90.4125)))
        assertEquals(place, readPlace("23.8103, 90.4125", ""))
        assertEquals(place, readPlace("২৩.৮১০৩ ৯০.৪১২৫", ""))
        assertEquals(place, readPlace("23.8103", "90.4125"))
        assertEquals(Reading.Wrong(R.string.fill_place_half), readPlace("23.8103", ""))
        assertEquals(Reading.Wrong(R.string.fill_place_half), readPlace("", "90.4"))
        assertEquals(Reading.Wrong(R.string.fill_latitude_wrong), readPlace("123.8, 90.4", ""))
        assertEquals(Reading.Wrong(R.string.fill_longitude_wrong), readPlace("23.8", "190"))
    }

    @Test
    fun `a search finds the same letters however they were typed`() {
        val names = listOf("বড়াইগ্রাম", "Village 12", "গ্রাম ১২", "Baraigram")

        fun search(query: String) = found(names, query, ::forSearch)
        // Bangla ড় as one sign and as ড with a dot under it.
        assertEquals(listOf(names[0]), search("বড\u09BC"))
        assertEquals(listOf(names[0]), search("ব\u09DCা"))
        assertEquals("a part of the letter", listOf(names[0]), search("বড"))
        assertEquals(listOf(names[2]), search("গ্\u200Dরাম ১২"))
        assertEquals(listOf(names[1], names[2]), search("12"))
        assertEquals(listOf(names[1]), search("১২ vill"))
        assertEquals(names, search(""))
        assertEquals(emptyList<String>(), search("nowhere"))
    }
}
