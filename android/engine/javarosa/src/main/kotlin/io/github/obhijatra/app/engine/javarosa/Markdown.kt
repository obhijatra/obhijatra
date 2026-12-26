// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Mark
import io.github.obhijatra.app.engine.api.Text
import io.github.obhijatra.app.engine.api.TextNode

/**
 * Reads the formatting that ODK forms use: markdown (bold, italics, headings, lists, links) and a few HTML tags with a
 * style. Values that a rule put into the text are never read as formatting: a person's own words must not change it.
 */
internal object Markdown {
    /** Anything that could mean something here. Text without it needs no reading, which is nearly all text. */
    private val MARKUP = Regex("""[*_`\[\]<>#\\&\n\r]|^\s*(?:[-+]|\d+[.)])""")
    private val HEADING = Regex("""^\s{0,3}(#{1,6})\s+(.*)$""")
    private val BULLET = Regex("""^\s*[-*+]\s+(.*)$""")
    private val NUMBERED = Regex("""^\s*\d{1,9}[.)]\s+(.*)$""")

    /** Each value stands in the text as one character that no language uses, until the formatting has been read. */
    private const val FIRST_VALUE = '\uE000'
    private const val MOST_VALUES = 6_000
    private const val MOST_CHARACTERS = 50_000

    fun text(parts: List<Part>): Text {
        val plain = parts.joinToString("") { it.text }
        val words = parts.filter { !it.isValue }.joinToString("") { it.text }
        val isPlain = !MARKUP.containsMatchIn(words) || plain.length > MOST_CHARACTERS || parts.size > MOST_VALUES ||
            words.any { it in FIRST_VALUE..(FIRST_VALUE + MOST_VALUES) }
        if (isPlain) return Text.of(plain.trim())
        val values = parts.filter(Part::isValue).map(Part::text)
        var next = 0
        val source = parts.joinToString("") { if (it.isValue) (FIRST_VALUE + next++).toString() else it.text }
        val nodes = blocks(source.replace("\r\n", "\n").replace('\r', '\n').trim(), InlineReader(values, FIRST_VALUE))
        return Text.of(plainOf(nodes), nodes)
    }

    /** A piece of a text: words of the form, or a value that a rule gave. */
    class Part(val text: String, val isValue: Boolean)

    private fun blocks(source: String, inline: InlineReader): List<TextNode> {
        val blocks = ArrayList<TextNode>()
        val waiting = ArrayList<String>()

        fun addParagraph() {
            if (waiting.isNotEmpty()) blocks.add(TextNode.Paragraph(null, inline.read(waiting.joinToString("\n"))))
            waiting.clear()
        }

        for (line in source.lineSequence()) {
            val heading = HEADING.find(line)
            val bullet = if (heading == null) BULLET.find(line) else null
            val numbered = if (heading == null && bullet == null) NUMBERED.find(line) else null
            if (heading != null || bullet != null || numbered != null || line.isBlank()) addParagraph()
            when {
                heading != null -> {
                    val (signs, words) = heading.destructured
                    blocks.add(TextNode.Heading(signs.length, inline.read(words.trimEnd().trimEnd('#').trimEnd())))
                }

                bullet != null -> addItem(blocks, isNumbered = false, inline.read(bullet.groupValues[1]))

                numbered != null -> addItem(blocks, isNumbered = true, inline.read(numbered.groupValues[1]))

                !line.isBlank() -> waiting.add(line)
            }
        }
        addParagraph()
        // One paragraph is just text, as in most labels.
        val only = blocks.singleOrNull()
        return if (only is TextNode.Paragraph && only.style == null) only.children else blocks
    }

    private fun addItem(blocks: MutableList<TextNode>, isNumbered: Boolean, words: List<TextNode>) {
        val before = blocks.lastOrNull()
        val item = TextNode.Item(words)
        if (before is TextNode.Listing && before.isNumbered == isNumbered) {
            blocks[blocks.lastIndex] = before.copy(items = before.items + item)
        } else {
            blocks.add(TextNode.Listing(isNumbered, listOf(item)))
        }
    }

    fun plainOf(nodes: List<TextNode>): String = buildString { addPlain(nodes, this) }.trim()

    private fun addPlain(nodes: List<TextNode>, into: StringBuilder) {
        fun startLine() {
            if (into.isNotEmpty() && !into.endsWith('\n')) into.append('\n')
        }
        for (node in nodes) {
            when (node) {
                is TextNode.Words -> into.append(node.text)
                TextNode.Break -> into.append('\n')
                is TextNode.Link -> addPlain(node.children, into)
                is TextNode.Marked -> addPlain(node.children, into)
                is TextNode.Span -> addPlain(node.children, into)
                is TextNode.Listing -> addPlain(node.items, into)
                is TextNode.Heading -> startLine().also { addPlain(node.children, into) }
                is TextNode.Item -> startLine().also { addPlain(node.children, into) }
                is TextNode.Paragraph -> startLine().also { addPlain(node.children, into) }
                is TextNode.Block -> startLine().also { addPlain(node.children, into) }
            }
        }
    }
}

/** Reads what stands within a line. [values] are written where their characters are, from [firstValue] on. */
private class InlineReader(private val values: List<String>, private val firstValue: Char) {
    private class Found(val nodes: List<TextNode>, val end: Int)

    /** Signs whose other half was looked for in vain, up to the end of the text. */
    private var misses = 0

    fun read(source: String, depth: Int = 0): List<TextNode> {
        val nodes = ArrayList<TextNode>()
        val words = StringBuilder()

        fun addWords() {
            if (words.isNotEmpty()) nodes.add(TextNode.Words(words.toString()))
            words.setLength(0)
        }
        var at = 0
        while (at < source.length) {
            val found = if (depth < MOST_LEVELS) special(source, at, depth) else null
            if (found == null) {
                words.append(source[at++])
                continue
            }
            for (node in found.nodes) {
                if (node is TextNode.Words) {
                    words.append(node.text)
                } else {
                    addWords().also {
                        nodes.add(node)
                    }
                }
            }
            at = found.end
        }
        addWords()
        return nodes
    }

    private fun words(text: String, end: Int) = Found(listOf(TextNode.Words(text)), end)

    private fun special(s: String, at: Int, depth: Int): Found? = when (val c = s[at]) {
        '\\' -> s.getOrNull(at + 1)?.takeIf { it in ESCAPED }?.let { words(it.toString(), at + 2) }

        // A text full of lone signs would be gone through to its end for each of them.
        '*', '_', '`', '[', '<' -> if (misses < MOST_MISSES) opened(s, at, depth) else null

        '&' -> ENTITIES.entries.firstOrNull { s.startsWith(it.key, at) }?.let { words(it.value, at + it.key.length) }

        '\n' -> Found(listOf(TextNode.Break), at + 1)

        else -> values.getOrNull(c - firstValue)?.let { words(it, at + 1) }
    }

    private fun opened(s: String, at: Int, depth: Int): Found? = when (s[at]) {
        '`' -> quoted(s, at, depth)
        '[' -> link(s, at, depth)
        '<' -> tag(s, at, depth)
        else -> marked(s, at, depth)
    }

    private fun missed(): Nothing? = null.also { misses++ }

    private fun quoted(s: String, at: Int, depth: Int): Found? {
        val end = s.indexOf('`', at + 1).takeIf { it > at + 1 } ?: return missed()
        return Found(read(s.substring(at + 1, end), depth + 1), end + 1)
    }

    private fun marked(s: String, at: Int, depth: Int): Found? {
        val sign = s[at]
        val isDouble = s.getOrNull(at + 1) == sign
        val marker = if (isDouble) "$sign$sign" else "$sign"
        val start = at + marker.length
        val isInWord = sign == '_' && s.getOrNull(at - 1)?.isLetterOrDigit() == true
        if (isInWord || s.getOrNull(start)?.isWhitespace() != false) return null
        val end = endOf(s, start, marker) ?: return missed()
        val mark = if (isDouble) Mark.STRONG else Mark.EMPHASIS
        return Found(listOf(TextNode.Marked(mark, read(s.substring(start, end), depth + 1))), end + marker.length)
    }

    private fun endOf(s: String, start: Int, marker: String): Int? {
        var end = s.indexOf(marker, start + 1)
        while (end >= 0) {
            val after = s.getOrNull(end + marker.length)
            val isInWord = marker[0] == '_' && after?.isLetterOrDigit() == true
            // `*a **b** c*`: two signs are not the end of one.
            val isOther = marker.length == 1 && after == marker[0]
            if (!s[end - 1].isWhitespace() && !isInWord && !isOther) return end
            end = s.indexOf(marker, end + if (isOther) 2 else 1)
        }
        return null
    }

    private fun link(s: String, at: Int, depth: Int): Found? {
        val middle = s.indexOf("](", at)
        val end = if (middle < 0) -1 else s.indexOf(')', middle)
        if (end < 0 || s.indexOf('[', at + 1).let { it in 0 until middle }) return missed()
        val address =
            s.substring(middle + 2, end).trim().map { values.getOrNull(it - firstValue) ?: it }.joinToString("")
        val children = read(s.substring(at + 1, middle), depth + 1)
        val isSafe = Styles.isSafeAddress(address)
        return Found(if (isSafe) listOf(TextNode.Link(address, children)) else children, end + 1)
    }

    /** HTML that is not known here: its words stay, its tags go. */
    private fun tag(s: String, at: Int, depth: Int): Found? {
        if (s.startsWith("<!--", at)) {
            return Found(
                emptyList(),
                s.indexOf("-->", at).let { if (it < 0) s.length else it + 3 }
            )
        }
        val tag = Tag.at(s, at) ?: return missed()
        if (tag.name == "br") return Found(listOf(TextNode.Break), tag.end)
        if (tag.isClosing || tag.isEmpty || tag.name !in KNOWN) return Found(emptyList(), tag.end)
        val close = Tag.closing(s, tag) ?: return Found(emptyList(), tag.end).also { misses++ }
        val children = read(s.substring(tag.end, close.start), depth + 1)
        val style = tag.style?.let(Styles::read)
        val nodes = when (tag.name) {
            "b", "strong" -> listOf(TextNode.Marked(Mark.STRONG, children))
            "i", "em" -> listOf(TextNode.Marked(Mark.EMPHASIS, children))
            "u" -> listOf(TextNode.Marked(Mark.UNDERLINE, children))
            "p" -> listOf(TextNode.Paragraph(style, children))
            "div" -> listOf(TextNode.Block(style, children))
            else -> if (style == null) children else listOf(TextNode.Span(style, children))
        }
        return Found(nodes, close.end)
    }

    private companion object {
        const val MOST_LEVELS = 20
        const val MOST_MISSES = 500
        const val ESCAPED = "\\`*_{}[]()#+-.!<>&"
        val KNOWN = setOf("span", "p", "div", "b", "strong", "i", "em", "u")
        val ENTITIES = mapOf(
            "&amp;" to "&",
            "&lt;" to "<",
            "&gt;" to ">",
            "&quot;" to "\"",
            "&apos;" to "'",
            "&#39;" to "'",
            "&nbsp;" to "\u00A0"
        )
    }
}

/** An HTML tag in a text, from [start] to [end]. */
private class Tag(val name: String, val start: Int, val end: Int, val isClosing: Boolean, private val inside: String) {
    val isEmpty: Boolean get() = inside.trimEnd().endsWith('/')

    /** Read only when asked for: most tags are only passed on the way to the end of another. */
    val style: String? get() = STYLE.find(inside)?.groupValues?.let { it[1] + it[2] }

    companion object {
        private val STYLE = Regex("""\sstyle\s*=\s*(?:"([^"]*)"|'([^']*)')""", RegexOption.IGNORE_CASE)

        /** Null when it is only a sign, as in `a < b`. */
        fun at(s: String, start: Int): Tag? {
            val isClosing = s.getOrNull(start + 1) == '/'
            val from = if (isClosing) start + 2 else start + 1
            var at = from
            while (at < s.length && s[at].isLetterOrDigit() && s[at] < '\u0080') at++
            if (at == from || !s[from].isLetter()) return null
            val name = s.substring(from, at).lowercase()
            val close = endOf(s, at) ?: return null
            return Tag(name, start, close + 1, isClosing, s.substring(at, close))
        }

        private fun endOf(s: String, from: Int): Int? {
            var quote: Char? = null
            for (at in from until s.length) {
                val c = s[at]
                when {
                    quote != null -> if (c == quote) quote = null
                    c == '"' || c == '\'' -> quote = c
                    c == '>' -> return at
                    c == '<' -> return null
                }
            }
            return null
        }

        /** The end of an open tag, past others of the same name inside it. */
        fun closing(s: String, open: Tag): Tag? {
            var depth = 1
            var at = s.indexOf('<', open.end)
            while (at >= 0) {
                val tag = at(s, at)
                if (tag?.name == open.name && !tag.isEmpty) depth += if (tag.isClosing) -1 else 1
                if (tag != null && depth == 0) return tag
                at = s.indexOf('<', tag?.end ?: (at + 1))
            }
            return null
        }
    }
}
