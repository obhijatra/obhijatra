// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.api

/** Words of a form, with the formatting that forms may use. */
class Text private constructor(
    /** Without formatting: for search, screen readers and titles. */
    val plain: String,
    private val formatted: List<TextNode>?
) {
    /** The same words with their formatting. */
    val nodes: List<TextNode>
        get() = formatted ?: if (plain.isEmpty()) emptyList() else listOf(TextNode.Words(plain))

    override fun equals(other: Any?): Boolean = other is Text && other.plain == plain && other.formatted == formatted

    override fun hashCode(): Int = 31 * plain.hashCode() + formatted.hashCode()

    override fun toString(): String = plain

    companion object {
        /** A list can have thousands of these, so words without formatting hold nothing else. */
        fun of(words: String): Text = Text(words, null)

        fun of(plain: String, nodes: List<TextNode>): Text = Text(plain, nodes)
    }
}

/** A piece of formatted text. There is no raw HTML in it: tags the form language does not know are left out. */
sealed interface TextNode {
    data class Words(val text: String) : TextNode

    data object Break : TextNode

    /** Only `http`, `https`, `mailto` and `tel` addresses. */
    data class Link(val address: String, val children: List<TextNode>) : TextNode

    /** [level] is 1 to 6. */
    data class Heading(val level: Int, val children: List<TextNode>) : TextNode

    data class Marked(val mark: Mark, val children: List<TextNode>) : TextNode

    /** With a dot before each of the [items], which are [Item]s. Numbers are part of the words. */
    data class Listing(val items: List<TextNode>) : TextNode

    data class Item(val children: List<TextNode>) : TextNode

    data class Paragraph(val style: TextStyle?, val children: List<TextNode>) : TextNode

    data class Block(val style: TextStyle?, val children: List<TextNode>) : TextNode

    data class Span(val style: TextStyle, val children: List<TextNode>) : TextNode
}

enum class Mark { STRONG, EMPHASIS, UNDERLINE }

/** Styles as the form writes them (CSS values), only those that can do no harm. */
data class TextStyle(
    val colour: String? = null,
    val fontFamily: String? = null,
    val fontSize: String? = null,
    val align: TextAlignment? = null
)

enum class TextAlignment { LEFT, CENTRE, RIGHT }

/** Names of files that came with the form, as [FormFiles] knows them. */
data class Media(
    val image: String? = null,
    val bigImage: String? = null,
    val audio: String? = null,
    val video: String? = null
) {
    companion object {
        val NONE = Media()
    }
}
