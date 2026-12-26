// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.AnswerFile
import io.github.obhijatra.app.engine.api.GeoPoint
import io.github.obhijatra.app.engine.api.QuestionType
import io.github.obhijatra.app.engine.api.RangeSettings
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

/** What answers look like in the record, as the browser app writes them. */
class AnswersTest {
    private val scale = RangeSettings(0.0, 1.0, 0.1, null, null, emptyList())

    private fun write(type: QuestionType, answer: Answer) =
        Answers.encode(type, answer, scale) { listOf("a", "b", "c") }

    private fun several(vararg values: String) = Answer.Several(values.toList())

    private fun number(value: Number) = Answer.Number(value.toDouble())

    private fun place(latitude: Double, longitude: Double, accuracy: Double? = null) =
        Answer.Place(GeoPoint(latitude, longitude, null, accuracy))

    @Test
    fun answersAreWrittenAsTheStandardSays() {
        val expected = listOf(
            Triple(QuestionType.TEXT, Answer.Text("ক\u09C7\u09BE\u0000"), "ক\u09CB"),
            Triple(QuestionType.TEXT, Answer.Text("half \uD83D pair"), "half  pair"),
            Triple(QuestionType.INTEGER, number(-7), "-7"),
            Triple(QuestionType.DECIMAL, number(0.1), "0.1"),
            Triple(QuestionType.DECIMAL, number(0.0000001), "0.0000001"),
            Triple(QuestionType.DECIMAL, number(-2.5e-9), "-0.0000000025"),
            Triple(QuestionType.DECIMAL, number(1e21), "1000000000000000000000"),
            Triple(QuestionType.RANGE, number(0.1 + 0.2), "0.3"),
            Triple(QuestionType.DATE, Answer.Date("2024-02-29"), "2024-02-29"),
            Triple(QuestionType.DATE, Answer.Date("0099-01-01"), "0099-01-01"),
            Triple(QuestionType.TIME, Answer.Time("09:05"), "09:05:00"),
            Triple(QuestionType.DATETIME, Answer.DateTime("2026-12-26T14:05:00Z"), "2026-12-26T14:05:00.000Z"),
            Triple(
                QuestionType.DATETIME,
                Answer.DateTime("2026-12-26T14:05:00.5+05:45"),
                "2026-12-26T14:05:00.500+05:45"
            ),
            Triple(QuestionType.SELECT_ONE, Answer.One("b"), "b"),
            Triple(QuestionType.SELECT_MULTIPLE, several("c", "a", "c"), "a c"),
            Triple(QuestionType.RANK, several("c", "a", "b"), "c a b"),
            Triple(QuestionType.GEOPOINT, place(23.7, 90.0, 4.0), "23.7 90.0 0.0 4.0"),
            Triple(QuestionType.GEOPOINT, place(0.0000004, 90.0, 4.0), "0.0000004 90.0 0.0 4.0"),
            Triple(QuestionType.ACKNOWLEDGE, Answer.Acknowledged, "OK")
        )
        for ((type, answer, text) in expected) assertEquals("$type $answer", text, write(type, answer))
    }

    @Test
    fun answersThatDoNotFitAreRefused() {
        val line = Answer.Places(listOf(GeoPoint(1.0, 1.0)))
        val wrong = listOf(
            QuestionType.INTEGER to number(1.5),
            QuestionType.INTEGER to number(2147483648.0),
            QuestionType.INTEGER to number(Double.NaN),
            QuestionType.DECIMAL to number(Double.POSITIVE_INFINITY),
            QuestionType.DECIMAL to Answer.Text("5"),
            QuestionType.RANGE to number(1.1),
            QuestionType.RANGE to number(0.15),
            QuestionType.DATE to Answer.Date("2026-02-29"),
            QuestionType.DATE to Answer.Date("26/12/2026"),
            QuestionType.TIME to Answer.Time("24:00"),
            QuestionType.DATETIME to Answer.DateTime("2026-12-26"),
            QuestionType.DATETIME to Answer.DateTime("2026-13-01T10:00"),
            QuestionType.SELECT_ONE to Answer.One("d"),
            QuestionType.SELECT_MULTIPLE to several("a", "d"),
            QuestionType.RANK to several("a", "b"),
            QuestionType.RANK to several("a", "b", "b"),
            QuestionType.GEOPOINT to place(91.0, 0.0),
            QuestionType.GEOPOINT to place(0.0, 0.0, -1.0),
            QuestionType.GEOTRACE to line,
            QuestionType.IMAGE to Answer.Text("a.jpg")
        )
        for ((type, answer) in wrong) assertThrows("$type $answer", Refused::class.java) { write(type, answer) }
    }

    @Test
    fun shapesAreClosed() {
        fun shape(vararg places: Pair<Int, Int>) =
            Answer.Places(places.map { GeoPoint(it.first.toDouble(), it.second.toDouble()) })
        val written = write(QuestionType.GEOSHAPE, shape(0 to 0, 0 to 1, 1 to 1))
        assertEquals(4, written.split(';').size)
        assertThrows(Refused::class.java) { write(QuestionType.GEOSHAPE, shape(0 to 0, 0 to 1, 0 to 0)) }
        assertEquals(4, (Answers.decode(QuestionType.GEOSHAPE, written) as Answer.Places).points.size)
    }

    @Test
    fun answersComeBackFromWhatIsWritten() {
        assertEquals(place(23.7, 90.0), Answers.decode(QuestionType.GEOPOINT, "23.7 90"))
        assertEquals(several("b", "a"), Answers.decode(QuestionType.RANK, "b a"))
        for (text in listOf("", "x")) assertEquals(null, Answers.decode(QuestionType.INTEGER, text))
    }

    @Test
    fun filesGetNamesWithATimeAndAKnownExtension() {
        val files = RecordFiles(emptyList()) { 1000 }
        assertTrue(files.newName("audio/webm;codecs=opus", null).matches(Regex("1000-[a-z0-9]+\\.weba")))
        assertTrue(files.newName("", "report.DOCX").endsWith(".docx"))
        assertTrue(files.newName("", "evil.a/b").endsWith(".bin"))
        assertTrue(files.newName("", null).endsWith(".bin"))
        files.put(AnswerFile("Audit.csv", "text/csv", 1))
        assertEquals("Audit.csv", files.own("audit.CSV")?.name)
    }

    @Test
    fun someNamesAreNotSafeForFiles() {
        val unsafe = listOf("../x", "a/b", "a\\b", ".x", "", "x\u0007", "x".repeat(201))
        for (name in unsafe) assertFalse(name, RecordFiles.isSafe(name))
        assertTrue(RecordFiles.isSafe("1766732700000-abc.jpg"))
    }
}
