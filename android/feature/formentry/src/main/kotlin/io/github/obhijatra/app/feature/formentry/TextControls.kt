// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import android.content.Context
import android.net.Uri
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.input.OutputTransformation
import androidx.compose.foundation.text.input.TextFieldLineLimits
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.derivedStateOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.withStyle
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsIconButton
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.core.text.composed
import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.Appearance
import io.github.obhijatra.app.engine.api.QuestionType

private val LINK = Regex("""https?://\S+""", RegexOption.IGNORE_CASE)
private const val LINES = 4
private const val MOST_LINES = 12

/** Words, a telephone number, an address or something secret. */
@Composable
internal fun TextControl(asked: Asked) {
    val appearance = asked.question.appearance
    val field = asked.typed(
        { answer -> listOf((answer as? Answer.Text)?.text.orEmpty()) },
        { (text) -> if (appearance.numbers) readDigits(text) else readText(text) }
    )
    val rows = asked.question.settings.rows?.toInt()
    var isShown by remember { mutableStateOf(false) }
    TypedBox(
        asked,
        field,
        keyboard = when {
            appearance.numbers -> KeyboardOptions(keyboardType = KeyboardType.Number, autoCorrectEnabled = false)
            appearance.url -> KeyboardOptions(keyboardType = KeyboardType.Uri, autoCorrectEnabled = false)
            appearance.masked -> KeyboardOptions(keyboardType = KeyboardType.Password, autoCorrectEnabled = false)
            else -> KeyboardOptions(KeyboardCapitalization.Sentences)
        },
        lines = if (appearance.multiline || rows != null) {
            val least = (rows ?: LINES).coerceIn(1, MOST_LINES)
            TextFieldLineLimits.MultiLine(least, maxOf(least, MOST_LINES))
        } else {
            TextFieldLineLimits.SingleLine
        },
        output = if (appearance.masked && !isShown) Masked else null,
        end = when {
            appearance.masked -> ({ ShowTyped(isShown) { isShown = !isShown } })
            appearance.url -> ({ OpenLink((asked.answer as? Answer.Text)?.text.orEmpty()) })
            else -> null
        }
    )
    CannotYet(appearance)
}

/** What the form wants the phone to do for this question, and the app cannot do yet. */
@Composable
private fun CannotYet(appearance: Appearance) {
    if (appearance.external != null) DsNotice(words(R.string.fill_other_app))
    if (appearance.printer != null) DsNotice(words(R.string.fill_printer))
    if (appearance.bearing) DsNotice(words(R.string.fill_compass_none))
}

private fun readText(text: String): Reading = Reading.Read(composed(text).takeIf { it.isNotBlank() }?.let(Answer::Text))

/** Telephone and card numbers: other digits become 0-9, the rest stays, and so does a 0 in front. */
internal fun readDigits(text: String): Reading {
    val digits = plainDigits(composed(text)).trim()
    if (digits.any(Char::isLetter)) return Reading.Wrong(R.string.fill_number_letters)
    return Reading.Read(digits.ifEmpty { null }?.let(Answer::Text))
}

/** Dots instead of letters; the record holds the letters. */
private val Masked = OutputTransformation { replace(0, length, "•".repeat(length)) }

@Composable
private fun ShowTyped(isShown: Boolean, onChange: () -> Unit) = DsIconButton(
    if (isShown) DsIcons.VisibilityOff else DsIcons.Visibility,
    words(if (isShown) R.string.fill_hide_typed else R.string.fill_show_typed),
    onChange
)

@Composable
private fun OpenLink(address: String) {
    if (!LINK.matches(address)) return
    val browser = LocalUriHandler.current
    DsIconButton(DsIcons.OpenInNew, words(R.string.fill_open_link), {
        try {
            browser.openUri(address)
        } catch (_: IllegalArgumentException) {
            // No app on this phone opens addresses.
        }
    })
}

/** A whole or decimal number in any digits, with or without commas. */
@Composable
internal fun NumberControl(asked: Asked) {
    val question = asked.question
    val isWhole = question.type == QuestionType.INTEGER
    val isGrouped = question.appearance.thousandsSeparator
    val show: Context.(Answer?) -> List<String> = { answer ->
        listOf((answer as? Answer.Number)?.let { formats.number(it.value, isGrouped) }.orEmpty())
    }
    val field = asked.typed(show) { (text) -> readNumber(text, isWhole) }
    val context = LocalContext.current
    if (isGrouped) {
        // Commas go in once the number is finished, never under the typing hand.
        LaunchedEffect(question.answer) { if (question.answer != null) field.rewrite(context.show(question.answer)) }
    }
    val box = @Composable { modifier: Modifier ->
        val type = if (isWhole) KeyboardType.Number else KeyboardType.Decimal
        TypedBox(asked, field, modifier, keyboard = KeyboardOptions(keyboardType = type, autoCorrectEnabled = false))
    }
    if (question.appearance.counter) Counter(asked, field, box) else box(Modifier)
    ReadsAs(asked, field, isWhole)
    CannotYet(question.appearance)
}

@Composable
private fun Counter(asked: Asked, field: TypedField, box: @Composable (Modifier) -> Unit) {
    val formats = formats()

    fun count(by: Int) {
        val now = (readNumber(field.texts.first(), whole = false) as? Reading.Read)?.answer as? Answer.Number
        asked.form.answers.put(field, listOf(formats.number((now?.value ?: 0.0) + by, isGrouped = false)))
    }
    Row(
        horizontalArrangement = Arrangement.spacedBy(DsTokens.space8),
        verticalAlignment = Alignment.CenterVertically
    ) {
        DsIconButton(DsIcons.Remove, words(R.string.fill_one_less), { count(-1) })
        box(Modifier.weight(1f))
        DsIconButton(DsIcons.Add, words(R.string.fill_one_more), { count(1) })
    }
}

/** What the text means, for people who type ৩৩ or 1,00,000. Only shown; nothing is checked while typing. */
@Composable
private fun ReadsAs(asked: Asked, field: TypedField, isWhole: Boolean) {
    val formats = formats()
    val said by remember(field, formats) {
        derivedStateOf {
            val text = field.boxes.first().text.toString()
            val number = (readNumber(text, isWhole) as? Reading.Read)?.answer as? Answer.Number
            number?.let { formats.number(it.value, isGrouped = false) }?.takeIf { asked.isAlone || it != text.trim() }
        }
    }
    said?.let { Reading(words(R.string.fill_reads_as), it) }
}

/** "Obhijatra reads this as: 33" */
@Composable
internal fun Reading(words: String, value: String) = Text(
    buildAnnotatedString {
        append(words)
        append(' ')
        withStyle(SpanStyle(Ds.colours.onSurface, fontWeight = DsTokens.weightStrong)) { append(value) }
    },
    color = Ds.colours.muted,
    style = DsType.caption
)
