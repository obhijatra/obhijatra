// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.getOrNull
import androidx.compose.ui.text.input.KeyboardType
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsIconButton
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.strings.DateStyle
import io.github.obhijatra.app.core.strings.Formats
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.QuestionType
import java.time.LocalDate
import java.util.Locale

/** Dates, times, and both together. Each has a box of its own, so that half an answer is kept too. */
@Composable
internal fun WhenControl(asked: Asked) {
    val question = asked.question
    val appearance = question.appearance
    val context = LocalContext.current
    val hasDate = question.type != QuestionType.TIME
    val hasTime = question.type != QuestionType.DATE
    val parts = partsOf(appearance)
    val count = remember(appearance, context) {
        val own = context.dayCountOf(appearance)
        if (own == null && appearance.date != null) context.ordinaryCount() else own
    }
    val months = monthNames()
    val reader = WhenReader(count, parts, months, hasDate, hasTime)
    val field = asked.typed({ reader.show(formats, it) }, reader::read)
    if (field.boxes.size > 1) FaultLine(asked)
    val both = hasDate && hasTime
    if (hasDate) {
        if (isUnknown(appearance.calendar)) DsNotice(words(R.string.android_question_calendar_not_yet))
        val label = if (both) words(R.string.fill_date) else null
        if (count == null) DateBox(asked, field, label) else DateParts(asked, field, count, parts)
    }
    if (hasTime) TimeBox(asked, field, field.boxes.lastIndex, if (both) words(R.string.fill_time) else null)
}

/** Reads and writes the boxes of a date, a time or both: one box or three for the date, one for the time. */
internal class WhenReader(
    private val count: DayCount?,
    private val parts: DayParts,
    private val months: List<String>,
    private val hasDate: Boolean,
    private val hasTime: Boolean
) {
    private val dateBoxes = when {
        !hasDate -> 0
        count == null -> 1
        else -> 3
    }

    fun read(texts: List<String>): Reading {
        val time = if (hasTime) readTime(texts.last()) else Reading.Read(null)
        if (!hasDate) return time
        val date = readDate(texts.take(dateBoxes))
        if (!hasTime || date is Reading.Wrong) return date
        if (time is Reading.Wrong) return time
        val day = ((date as Reading.Read).answer as? Answer.Date)?.iso
        val at = ((time as Reading.Read).answer as? Answer.Time)?.iso
        return when {
            day == null && at == null -> Reading.Read(null)
            day == null || at == null -> Reading.Wrong(R.string.fill_datetime_half)
            else -> Reading.Read(Answer.DateTime("${day}T$at"))
        }
    }

    private fun readDate(texts: List<String>): Reading {
        if (texts.all(String::isBlank)) return Reading.Read(null)
        val day = if (count == null) readDay(texts.single(), months) else dayInParts(count, texts)
        if (day != null) return Reading.Read(Answer.Date(day.toString()))
        return Reading.Wrong(if (count == null) R.string.fill_date_unclear else R.string.fill_date_half)
    }

    private fun dayInParts(count: DayCount, texts: List<String>): LocalDate? {
        val (year, month, day) = texts.map { plainDigits(it).trim().toIntOrNull() }
        val asked = CalendarDay(
            year ?: 0,
            (if (parts == DayParts.YEAR) 1 else month) ?: 0,
            (if (parts == DayParts.DAY) day else 1) ?: 0
        )
        return count.dayOf(asked)
    }

    fun show(formats: Formats, answer: Answer?): List<String> {
        val moment = (answer as? Answer.DateTime)?.let { momentIn(it.iso) }
        val day = moment?.toLocalDate() ?: (answer as? Answer.Date)?.let { dayIn(it.iso) }
        val time = moment?.toLocalTime() ?: (answer as? Answer.Time)?.let { clockIn(it.iso) }
        val texts = when {
            !hasDate -> emptyList()
            count == null -> listOf(day?.let { formats.typedDay(it) }.orEmpty())
            day == null -> listOf("", "", "")
            else -> count.of(day).let { listOf(formats.digits("${it.year}"), "${it.month}", "${it.day}") }
        }
        return if (hasTime) texts + time?.let(formats::time).orEmpty() else texts
    }
}

@Composable
private fun monthNames(): List<String> {
    val context = LocalContext.current
    return remember(context) { context.ordinaryCount().monthsOf(2024).map { it.name } }
}

/** 26/12/2026, as people type it. */
internal fun Formats.typedDay(day: LocalDate): String =
    digits("%02d/%02d/%04d".format(Locale.ROOT, day.dayOfMonth, day.monthValue, day.year))

@Composable
private fun DateBox(asked: Asked, field: TypedField, label: String?) {
    val formats = formats()
    val months = monthNames()
    var isOpen by rememberSaveable { mutableStateOf(false) }

    fun put(day: LocalDate) = asked.form.answers.put(field, listOf(formats.typedDay(day)) + field.texts.drop(1))
    if (label == null) Example(words(R.string.common_date_example))
    TypedBox(
        asked,
        field,
        label = label,
        hint = label?.let { words(R.string.common_date_example) },
        keyboard = KeyboardOptions(keyboardType = KeyboardType.Number, autoCorrectEnabled = false),
        end = { DsIconButton(DsIcons.CalendarToday, words(R.string.common_date_choose), { isOpen = true }) }
    )
    val read by remember(field, months) { derivedStateOf { readDay(field.boxes.first().text.toString(), months) } }
    read?.let { Reading(words(R.string.fill_reads_as), formats.date(it, DateStyle.FULL)) }
    DsButton(words(R.string.common_today), { put(LocalDate.now()) }, icon = DsIcons.CalendarToday)
    if (isOpen) {
        DateSheet(read, asked.label, { isOpen = false }) {
            isOpen = false
            put(it)
        }
    }
}

/** An example under the question, for a box whose label is the question itself. */
@Composable
internal fun Example(text: String, modifier: Modifier = Modifier) =
    Text(text, modifier, color = Ds.colours.muted, style = DsType.caption)

@Composable
private fun TimeBox(asked: Asked, field: TypedField, box: Int, label: String?) {
    val formats = formats()
    var isOpen by rememberSaveable { mutableStateOf(false) }
    if (label == null) Example(words(R.string.fill_time_example))
    TypedBox(
        asked,
        field,
        box = box,
        label = label,
        hint = label?.let { words(R.string.fill_time_example) },
        keyboard = KeyboardOptions(keyboardType = KeyboardType.Number, autoCorrectEnabled = false),
        end = { DsIconButton(DsIcons.Schedule, words(R.string.fill_time_choose), { isOpen = true }) }
    )
    val read by remember(field) { derivedStateOf { timeIn(field.boxes[box].text.toString()) } }
    if (asked.isAlone) read?.let { Reading(words(R.string.fill_reads_as), formats.time(it)) }
    if (isOpen) {
        TimeSheet(read, { isOpen = false }) {
            isOpen = false
            asked.form.answers.put(field, field.texts.dropLast(1) + formats.time(it))
        }
    }
}

/** Day, month and year apart: for calendars that no keyboard knows, and for dates without a day. */
@Composable
private fun DateParts(asked: Asked, field: TypedField, count: DayCount, parts: DayParts) {
    val formats = formats()
    val boxes = field.boxes.map { it.text.toString() }
    val now = remember(count) { count.of(LocalDate.now()) }
    val year = plainDigits(boxes[0]).trim().toIntOrNull()?.takeIf { it in 1..9999 }
    val months = remember(count, year) { count.monthsOf(year ?: now.year) }
    val month = boxes[1].toIntOrNull()

    fun put(vararg parts: Pair<Int, Int>) =
        asked.form.answers.put(field, boxes.mapIndexed { i, old -> parts.toMap()[i]?.toString() ?: old })
    if (parts == DayParts.DAY) {
        val days = month?.let { months.getOrNull(it - 1)?.days } ?: months.maxOf { it.days }
        PickSheet(
            words(R.string.fill_day),
            List(days) { formats.digits("${it + 1}") },
            boxes[2].toIntOrNull(),
            isGrid = true
        ) {
            put(2 to it)
        }
    }
    if (parts != DayParts.YEAR) {
        PickSheet(words(R.string.common_month), months.map { it.name }, month) {
            // A day that the month does not have is left out, so that it is chosen again.
            val day = boxes[2].toIntOrNull()?.takeIf { day -> day <= months[it - 1].days }
            val texts = listOf(boxes[0], "$it", day?.toString().orEmpty()) + boxes.drop(3)
            asked.form.answers.put(field, texts)
        }
    }
    TypedBox(
        asked,
        field,
        label = words(R.string.common_year),
        keyboard = KeyboardOptions(keyboardType = KeyboardType.Number, autoCorrectEnabled = false)
    )
    val today = when (parts) {
        DayParts.DAY -> R.string.common_today
        DayParts.MONTH -> R.string.fill_this_month
        DayParts.YEAR -> R.string.fill_this_year
    }
    DsButton(words(today), {
        val texts = listOf(formats.digits("${now.year}"), "${now.month}", "${now.day}") + boxes.drop(3)
        asked.form.answers.put(field, texts)
    }, icon = DsIcons.CalendarToday)
    val ordinary = (asked.question.answer as? Answer.Date)?.let { dayIn(it.iso) }
    if (ordinary != null && asked.question.appearance.let { it.calendar != null || it.date == null }) {
        Reading(words(R.string.fill_ordinary_date), formats.date(ordinary))
    }
}
