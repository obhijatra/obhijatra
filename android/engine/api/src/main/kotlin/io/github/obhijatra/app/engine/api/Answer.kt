// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.api

/** The type of a question. It says which kind of [Answer] it takes. */
enum class QuestionType(
    /** Its name on every platform, for wording and logs. */
    val key: String
) {
    /** [Answer.Text]. */
    TEXT("text"),
    BARCODE("barcode"),

    /** [Answer.Number]; for [INTEGER] a whole one within 32 bits, for [RANGE] one on its scale. */
    INTEGER("integer"),
    DECIMAL("decimal"),
    RANGE("range"),

    /** [Answer.Date], [Answer.Time], [Answer.DateTime]. */
    DATE("date"),
    TIME("time"),
    DATETIME("datetime"),

    /** [Answer.One]. */
    SELECT_ONE("select_one"),

    /** [Answer.Several]; for [RANK] every choice, the first one first. */
    SELECT_MULTIPLE("select_multiple"),
    RANK("rank"),

    /** [Answer.Place]. */
    GEOPOINT("geopoint"),

    /** [Answer.Places]. The last point of a [GEOSHAPE] is the first one again; it may be left out. */
    GEOTRACE("geotrace"),
    GEOSHAPE("geoshape"),

    /** [Answer.File]. */
    IMAGE("image"),
    AUDIO("audio"),
    VIDEO("video"),
    FILE("file"),

    /** [Answer.Acknowledged]. */
    ACKNOWLEDGE("acknowledge")
}

/** What answers a question. An answer that is not there is null. */
sealed interface Answer {
    data class Text(val text: String) : Answer

    data class Number(val value: Double) : Answer

    /** `2026-12-26` */
    data class Date(val iso: String) : Answer

    /** `14:05:00` */
    data class Time(val iso: String) : Answer

    /** `2026-12-26T14:05:00.000+06:00`. Without an offset it is the time on this phone's clock. */
    data class DateTime(val iso: String) : Answer

    data class One(val value: String) : Answer

    data class Several(val values: List<String>) : Answer

    data class Place(val point: GeoPoint) : Answer

    data class Places(val points: List<GeoPoint>) : Answer

    data class File(val file: AnswerFile) : Answer

    data object Acknowledged : Answer
}

data class GeoPoint(
    val latitude: Double,
    val longitude: Double,
    /** In metres. */
    val altitude: Double? = null,
    /** In metres. */
    val accuracy: Double? = null
)

/** A photo, recording or other file that answers a question. The app keeps the file itself, under this name. */
data class AnswerFile(val name: String, val type: String, val size: Long, val origin: FileOrigin = FileOrigin.RECORD)

enum class FileOrigin {
    /** A file of this record. */
    RECORD,

    /** A picture the form put there itself; [FormFiles] has it. */
    FORM,

    /** The record names it, but this phone does not have it. Its size is not known. */
    ELSEWHERE
}
