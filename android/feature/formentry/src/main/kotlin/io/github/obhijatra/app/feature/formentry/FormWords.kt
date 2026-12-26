// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.LinkAnnotation
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextLinkStyles
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.intl.LocaleList
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.text.withLink
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.TextUnit
import androidx.compose.ui.unit.em
import androidx.core.graphics.toColorInt
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.strings.Formats
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.engine.api.Heading
import io.github.obhijatra.app.engine.api.Language
import io.github.obhijatra.app.engine.api.Mark
import io.github.obhijatra.app.engine.api.Text as Wording
import io.github.obhijatra.app.engine.api.TextNode
import io.github.obhijatra.app.engine.api.TextStyle as WordStyle

/** The language of the form's own words, for the voice of a screen reader. Null when the form does not say. */
internal val LocalFormLanguage = compositionLocalOf<LocaleList?> { null }

/** Languages that forms name without giving their tag. */
private val NAMED = mapOf(
    "bangla" to "bn", "bengali" to "bn", "বাংলা" to "bn", "english" to "en", "french" to "fr", "français" to "fr",
    "spanish" to "es", "español" to "es", "portuguese" to "pt", "hindi" to "hi", "nepali" to "ne", "arabic" to "ar",
    "urdu" to "ur", "burmese" to "my", "swahili" to "sw"
)

internal fun languageTagOf(languages: List<Language>, name: String): String? =
    languages.find { it.name == name }?.tag ?: NAMED[name.trim().lowercase()]

/**
 * Words of the form with the formatting it gave them. Its colours are made for white paper, so they are left out
 * in the dark and where the person has asked for strong colours.
 */
@Composable
internal fun FormWords(
    words: Wording,
    modifier: Modifier = Modifier,
    style: TextStyle = DsType.body,
    colour: Color = Color.Unspecified,
    end: AnnotatedString? = null
) {
    val language = LocalFormLanguage.current
    val hasColours = !Ds.colours.highVisibility && Ds.colours.surface.luminance() > 0.5f
    val link = Ds.colours.primary
    val formats = formats()
    val text = remember(words, language, hasColours, link, formats, end) {
        buildAnnotatedString {
            withStyle(SpanStyle(localeList = language)) { Writer(this, hasColours, link, formats).write(words.nodes) }
            end?.let(::append)
        }
    }
    Text(text, modifier, colour, style = style)
}

/** Paragraphs, lists and headings all become lines of one text: a question is read as one thing. */
private class Writer(
    private val out: AnnotatedString.Builder,
    private val hasColours: Boolean,
    private val linkColour: Color,
    private val formats: Formats
) {
    private var isAtStart = true

    fun write(nodes: List<TextNode>) = nodes.forEach(::write)

    private fun write(node: TextNode) {
        when (node) {
            is TextNode.Words -> say(node.text)

            TextNode.Break -> say("\n")

            is TextNode.Link -> out.withLink(LinkAnnotation.Url(node.address, linkStyle())) { write(node.children) }

            is TextNode.Heading -> line {
                styled(SpanStyle(fontWeight = FontWeight.Bold, fontSize = HEADINGS[node.level.coerceIn(1, 3) - 1].em)) {
                    write(node.children)
                }
            }

            is TextNode.Marked -> styled(styleOf(node.mark)) { write(node.children) }

            is TextNode.Listing -> node.items.forEachIndexed { i, item ->
                line {
                    say(if (node.isNumbered) "${formats.digits("${i + 1}")}. " else "•  ")
                    write(listOf(item))
                }
            }

            is TextNode.Item -> write(node.children)

            is TextNode.Paragraph -> line { styled(node.style?.let(::spanOf)) { write(node.children) } }

            is TextNode.Block -> line { styled(node.style?.let(::spanOf)) { write(node.children) } }

            is TextNode.Span -> styled(spanOf(node.style)) { write(node.children) }
        }
    }

    private fun say(text: String) {
        if (text.isEmpty()) return
        out.append(text)
        isAtStart = text.endsWith('\n')
    }

    private fun line(write: () -> Unit) {
        if (!isAtStart) say("\n")
        write()
        if (!isAtStart) say("\n")
    }

    private fun styled(style: SpanStyle?, write: () -> Unit) {
        if (style == null) write() else out.withStyle(style) { write() }
    }

    private fun linkStyle() = TextLinkStyles(SpanStyle(color = linkColour, textDecoration = TextDecoration.Underline))

    private fun styleOf(mark: Mark) = when (mark) {
        Mark.STRONG -> SpanStyle(fontWeight = FontWeight.Bold)

        // Bangla letters have no slanted form, and a machine-made one is hard to read.
        Mark.EMPHASIS -> SpanStyle(fontWeight = FontWeight.SemiBold)

        Mark.UNDERLINE -> SpanStyle(textDecoration = TextDecoration.Underline)
    }

    private fun spanOf(style: WordStyle) = SpanStyle(
        color = style.colour?.takeIf { hasColours }?.let(::colourIn) ?: Color.Unspecified,
        fontSize = style.fontSize?.let(::sizeIn)?.em ?: TextUnit.Unspecified
    )

    private companion object {
        val HEADINGS = listOf(1.3f, 1.2f, 1.1f)
    }
}

/** `#a00000` or `red`. */
internal fun colourIn(css: String): Color? = try {
    val short = SHORT_COLOUR.matchEntire(css.trim())
    val long = short?.destructured?.let { (r, g, b) -> "#$r$r$g$g$b$b" } ?: css.trim()
    Color(long.toColorInt())
} catch (_: IllegalArgumentException) {
    null
}

private val SHORT_COLOUR = Regex("""#([\da-fA-F])([\da-fA-F])([\da-fA-F])""")
private val SIZE = Regex("""([\d.]+)\s*(px|pt|r?em|%)""")

/** A size as a share of the ordinary one, within what still fits a phone. */
internal fun sizeIn(css: String): Float? {
    val (number, unit) = SIZE.matchEntire(css.trim())?.destructured ?: return null
    val n = number.toFloatOrNull() ?: return null
    val share = when (unit) {
        "px" -> n / 16
        "pt" -> n / 12
        "%" -> n / 100
        else -> n
    }
    return share.coerceIn(0.8f, 2f)
}
