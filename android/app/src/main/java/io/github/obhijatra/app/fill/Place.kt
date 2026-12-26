// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.fill

import org.json.JSONException
import org.json.JSONObject

/** Where the person was in a form. It is kept with the answers and encrypted like them. */
internal data class Place(
    /** The page of the form; null at its end. */
    val at: String?,
    val language: String?,
    /** A file that was on its way into the store when this was written. */
    val arriving: Arriving? = null
) {
    fun asText(): String = JSONObject()
        .put(AT, at)
        .put(LANGUAGE, language)
        .put(FILE, arriving?.let { JSONObject().put(NAME, it.name).put(TYPE, it.type).put(QUESTION, it.question) })
        .toString()

    companion object {
        private const val AT = "at"
        private const val LANGUAGE = "language"
        private const val FILE = "file"
        private const val NAME = "name"
        private const val TYPE = "type"
        private const val QUESTION = "question"

        /** The first page when nothing is known, as for a draft that came from elsewhere. */
        fun of(text: String?): Place = try {
            val place = JSONObject(text.orEmpty())
            val file = place.optJSONObject(FILE)
            Place(
                place.text(AT),
                place.text(LANGUAGE),
                file?.let { Arriving(it.getString(NAME), it.getString(TYPE), it.getString(QUESTION)) }
            )
        } catch (_: JSONException) {
            Place("", null)
        }

        private fun JSONObject.text(name: String): String? = if (isNull(name)) null else getString(name)
    }
}

/** The file, and the path of the question that it answers. */
internal data class Arriving(val name: String, val type: String, val question: String)
