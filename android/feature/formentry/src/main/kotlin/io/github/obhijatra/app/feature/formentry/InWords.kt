// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import android.content.Context
import io.github.obhijatra.app.core.strings.Formats
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.Choice
import io.github.obhijatra.app.engine.api.EntryNode
import io.github.obhijatra.app.engine.api.FormNode
import io.github.obhijatra.app.engine.api.GeoPoint
import io.github.obhijatra.app.engine.api.QuestionNode
import io.github.obhijatra.app.engine.api.QuestionType
import io.github.obhijatra.app.engine.api.Text
import java.math.BigDecimal
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.LocalTime
import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeParseException
import java.util.Locale

// Forms and their answers in words, for lists, cards and reading back.

/** What one entry of a repeat is called: "Household member". */
internal fun Context.entryName(label: Text?): String = label.said() ?: words(R.string.fill_entry)

/** What the form calls this entry, such as "Rahima". Where it calls all of them the same: "Household member 2". */
internal fun Context.entryTitle(entry: EntryNode, repeat: Text?): String =
    entryTitle(entry.label, repeat, entry.position)

internal fun Context.entryTitle(own: Text?, repeat: Text?, position: Int): String {
    val name = entryName(repeat)
    return own.said()?.takeIf { it != name } ?: words(R.string.fill_entry_title, "label" to name, "n" to position)
}

internal fun Context.titleOf(entry: EntrySpot): String = entryTitle(entry.name, entry.label, entry.position)

internal fun nameOf(node: FormNode): String = node.label.said() ?: node.field.substringAfterLast('/')

/** A choice by its name; one that has left its list since it was chosen says so. */
internal fun Context.titleOf(choice: Choice): String {
    val name = nameOf(choice)
    return if (choice.isGone) "$name (${words(R.string.fill_choice_gone)})" else name
}

internal fun Text?.said(): String? = this?.plain?.takeIf { it.isNotBlank() }

private val LANGUAGE_TAG = Regex("""\s*\([\w-]+\)\s*$""")

/** `বাংলা (bn)` as people call it. */
internal fun languageName(name: String): String = name.replace(LANGUAGE_TAG, "").ifEmpty { name }

/** What stands for an answer that must not be read over a shoulder. */
internal const val MASK = "••••"

private const val COORDINATE = "%.5f"

/** An answer as people would say it; empty when there is none. */
internal fun Context.said(question: QuestionNode, answer: Answer? = question.answer): String {
    val name = { value: String -> question.choices.find { it.value == value }?.let(::titleOf) ?: value }
    val appearance = question.appearance
    return when (answer) {
        null -> ""

        is Answer.Text -> if (appearance.masked || appearance.hidden) MASK else answer.text

        is Answer.Number -> formats.number(answer.value, appearance.thousandsSeparator)

        is Answer.Date -> dayIn(answer.iso)?.let { said(it, appearance) } ?: answer.iso

        is Answer.Time -> clockIn(answer.iso)?.let(formats::time) ?: answer.iso

        is Answer.DateTime -> momentIn(answer.iso)?.let {
            "${said(it.toLocalDate(), appearance)}, ${formats.time(it.toLocalTime())}"
        } ?: answer.iso

        is Answer.One -> name(answer.value)

        is Answer.Several -> formats.list(answer.values.map(name))

        is Answer.Place -> formats.place(answer.point)

        is Answer.Places -> words(R.string.fill_points, "n" to answer.points.size)

        is Answer.File -> "${words(kindOf(question.type))} (${formats.bytes(answer.file.size)})"

        Answer.Acknowledged -> words(R.string.fill_acknowledged)
    }
}

internal fun kindOf(type: QuestionType): Int = when (type) {
    QuestionType.IMAGE -> R.string.fill_a_image
    QuestionType.AUDIO -> R.string.fill_a_audio
    QuestionType.VIDEO -> R.string.fill_a_video
    else -> R.string.fill_a_file
}

/** A number with every digit it has. */
internal fun Formats.number(value: Double, isGrouped: Boolean): String {
    val plain = plainNumber(value)
    if (!isGrouped) return digits(plain)
    val whole = plain.substringBefore('.')
    val fraction = plain.removePrefix(whole)
    val sign = if (whole.startsWith("-")) "-" else ""
    return sign + number(BigDecimal(whole).abs()) + digits(fraction)
}

internal fun Formats.degrees(value: Double): String = digits(COORDINATE.format(Locale.ROOT, value))

internal fun Formats.place(point: GeoPoint): String = "${degrees(point.latitude)}, ${degrees(point.longitude)}"

private val ISO_DAY = Regex("""\d{4}-\d{2}-\d{2}""")
private val PLAIN_NUMBER = Regex("""-?\d+(\.\d+)?""")

/** What the form worked out, which it gives as text: 13 as ১৩ to Bangla readers, 2026-12-26 as a date. */
internal fun Context.workedOut(value: String): String = when {
    ISO_DAY.matches(value) -> dayIn(value)?.let { formats.date(it) } ?: value
    PLAIN_NUMBER.matches(value) -> formats.digits(value)
    else -> value
}

internal fun dayIn(iso: String): LocalDate? = parsed { LocalDate.parse(iso.take(10)) }

internal fun clockIn(iso: String): LocalTime? = parsed { LocalTime.parse(iso.take(5)) }

/** On this phone's clock, wherever it was written down. */
internal fun momentIn(iso: String): LocalDateTime? =
    parsed { OffsetDateTime.parse(iso).atZoneSameInstant(ZoneId.systemDefault()).toLocalDateTime() }
        ?: parsed { LocalDateTime.parse(iso) }

private fun <T> parsed(read: () -> T): T? = try {
    read()
} catch (_: DateTimeParseException) {
    null
}
