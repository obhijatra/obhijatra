// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.fill

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config

/** What a record is called, and what is noted about where the person was. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36])
internal class RecordFactsTest {
    private val texts = setOf("village", "member/name")

    private fun record(answers: String, name: String = "") = """<?xml version="1.0"?>
        <data xmlns:orx="http://openrosa.org/xforms" id="form"> $answers
        <orx:meta><orx:instanceID>uuid:1</orx:instanceID><orx:instanceName>$name</orx:instanceName></orx:meta></data>"""

    private fun titleOf(answers: String, name: String = ""): String =
        RuntimeEnvironment.getApplication().titleOf(RecordFacts.of(record(answers, name), texts))

    @Test
    fun `the form's own name for it comes first`() {
        assertEquals("House 7", titleOf("<village>Palm Bend</village>", "House 7"))
        assertEquals("uuid:1", RecordFacts.of(record("<village/>"), texts).instance)
    }

    @Test
    fun `without a name it is the first answer in words`() {
        assertEquals(
            "Asha & Co.",
            titleOf("<count>7</count><village/><member><name> Asha &amp; Co. </name></member><village>x</village>")
        )
        // What a form puts between two answers is no name.
        assertEquals("Palm Bend", titleOf("<village>Palm Bend</village>", " · "))
        val long = titleOf("<village>${"ab ".repeat(60)}</village>")
        assertEquals(80, long.length)
        assertTrue(long.endsWith("…"))
    }

    @Test
    fun `without any words it is the day`() {
        val title = titleOf("<count>7</count>")
        assertTrue(title, title.isNotEmpty() && "7" != title && title.any(Char::isDigit))
    }

    @Test
    fun `a place is remembered whole, and a strange one is the beginning`() {
        val place = Place("/data/member[2]/name", "বাংলা (bn)", Arriving("a.jpg", "image/jpeg", "/data/photo"))
        assertEquals(place, Place.of(place.asText()))
        val end = Place(at = null, language = null)
        assertEquals(end, Place.of(end.asText()))
        listOf(null, "", "3", "{", "{}x").forEach { assertEquals("", Place.of(it).at.orEmpty()) }
        assertEquals("", Place.of(null).at)
    }
}
