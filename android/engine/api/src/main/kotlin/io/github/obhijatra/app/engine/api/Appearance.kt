// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.api

/** The `appearance` words of a question or group, read into what they ask of the screen. */
data class Appearance(
    val text: String = "",
    /** Share of the row, 1 to 12, on a grid form (`w1` to `w12`). */
    val width: Int? = null,
    val columns: Columns? = null,
    val calendar: CalendarKind? = null,
    /** Go to the next screen as soon as a choice is made. */
    val quick: Boolean = false,
    val minimal: Boolean = false,
    val autocomplete: Boolean = false,
    val noButtons: Boolean = false,
    val imageMap: Boolean = false,
    val likert: Boolean = false,
    val list: ListPart? = null,
    val map: MapUse? = null,
    val multiline: Boolean = false,
    val numbers: Boolean = false,
    val url: Boolean = false,
    val thousandsSeparator: Boolean = false,
    val masked: Boolean = false,
    val hidden: Boolean = false,
    val counter: Boolean = false,
    val bearing: Boolean = false,
    val date: DateStyle? = null,
    val range: RangeStyle? = null,
    val noTicks: Boolean = false,
    val capture: CaptureStyle? = null,
    val fieldList: Boolean = false,
    val tableList: Boolean = false,
    /** Another Android app that answers the question (`ex:…`). */
    val external: String? = null,
    val printer: String? = null,
    /** The `search(…)` words as written; the choices have already been taken from the file. */
    val search: String? = null,
    /** Words that are not known here, kept for the screen to use or ignore. */
    val others: List<String> = emptyList()
)

sealed interface Columns {
    /** As many as fit. */
    data object Automatic : Columns

    /** As many as fit, each as wide as its words. */
    data object Packed : Columns

    data class Fixed(val count: Int) : Columns
}

enum class CalendarKind { ETHIOPIAN, COPTIC, ISLAMIC, BIKRAM_SAMBAT, MYANMAR, PERSIAN, BUDDHIST }

/** Rows of a table of choices: [LABELS] heads the columns, [BUTTONS] has no labels of its own. */
enum class ListPart { LABELS, BUTTONS }

/** [SHOW] lets the person choose on a map, [PLACE] also lets them move the marker. */
enum class MapUse { SHOW, PLACE }

enum class DateStyle { SPINNER, MONTH_YEAR, YEAR }

enum class RangeStyle { VERTICAL, PICKER, RATING }

enum class CaptureStyle { NEW, FRONT, ANNOTATE, DRAW, SIGNATURE }
