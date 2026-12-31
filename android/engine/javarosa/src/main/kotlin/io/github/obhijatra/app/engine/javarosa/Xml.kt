// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.core.text.composed
import io.github.obhijatra.app.engine.api.FormErrorCode
import io.github.obhijatra.app.engine.api.FormException
import java.io.ByteArrayInputStream
import java.io.IOException
import java.io.InputStreamReader
import java.io.Reader
import java.io.StringReader
import java.nio.charset.CodingErrorAction
import java.nio.charset.StandardCharsets
import org.kxml2.io.KXmlParser
import org.kxml2.kdom.Document
import org.kxml2.kdom.Element
import org.kxml2.kdom.Node
import org.xmlpull.v1.XmlPullParser
import org.xmlpull.v1.XmlPullParserException

internal const val XFORMS = "http://www.w3.org/2002/xforms"
internal const val JAVAROSA = "http://openrosa.org/javarosa"
internal const val OPENROSA = "http://openrosa.org/xforms"
internal const val ODK = "http://www.opendatakit.org/xforms"

/**
 * Reads XML from outside the app into the small document model that the form engine takes as well. The text is
 * never held in memory as a whole besides the bytes it came in, and nesting is counted while reading, because a
 * document model that is read by recursion ends in a crash when a file is nested deeply enough.
 */
internal object Xml {
    /** The same limits as the server applies when a form is published. */
    const val MOST_BYTES = 20 * 1024 * 1024
    const val MOST_LEVELS = 100

    /** [malformed] is what to say when it is not XML: a form and a record are told apart by it. */
    fun read(bytes: ByteArray, malformed: FormErrorCode): Document {
        if (bytes.size > MOST_BYTES) throw FormException(FormErrorCode.FORM_TOO_LARGE)
        FormGuard.check(bytes, malformed)
        val start = firstCharacter(bytes)
        val decoder = StandardCharsets.UTF_8.newDecoder()
            .onMalformedInput(CodingErrorAction.REPORT)
            .onUnmappableCharacter(CodingErrorAction.REPORT)
        return read(InputStreamReader(ByteArrayInputStream(bytes, start, bytes.size - start), decoder), malformed)
    }

    fun read(text: String, malformed: FormErrorCode): Document {
        if (text.length > MOST_BYTES) throw FormException(FormErrorCode.FORM_TOO_LARGE)
        if (FormGuard.declaresTypes(text)) throw FormException(FormErrorCode.FORM_HAS_DOCTYPE)
        return read(StringReader(text.trimStart('\uFEFF', ' ', '\n', '\r', '\t')), malformed)
    }

    private fun read(reader: Reader, malformed: FormErrorCode): Document {
        val parser = KXmlParser()
        try {
            parser.setFeature(XmlPullParser.FEATURE_PROCESS_NAMESPACES, true)
            parser.setInput(reader)
            return build(parser)
        } catch (e: XmlPullParserException) {
            throw FormException(malformed, cause = e)
        } catch (e: IOException) {
            // Also bytes that are not UTF-8.
            throw FormException(malformed, cause = e)
        }
    }

    private fun build(parser: XmlPullParser): Document {
        val document = Document()
        val open = ArrayDeque<Node>()
        open.addLast(document)
        while (true) {
            when (parser.next()) {
                XmlPullParser.START_TAG -> {
                    if (open.size > MOST_LEVELS) throw FormException(FormErrorCode.FORM_TOO_DEEP)
                    val element = elementAt(parser)
                    open.last().addChild(Node.ELEMENT, element)
                    open.addLast(element)
                }

                XmlPullParser.END_TAG -> open.removeLast()

                XmlPullParser.TEXT -> if (open.size > 1) open.last().addChild(Node.TEXT, parser.text)

                // The parser says nothing about a file that was cut off.
                XmlPullParser.END_DOCUMENT -> return document.takeIf { open.size == 1 && it.isWhole() }
                    ?: throw XmlPullParserException("the document has no end, or not one root")
            }
        }
    }

    private fun Document.isWhole() = (0 until childCount).count { getType(it) == Node.ELEMENT } == 1

    private fun elementAt(parser: XmlPullParser): Element {
        val element = Element()
        element.namespace = parser.namespace.orEmpty()
        element.name = parser.name
        for (i in parser.getNamespaceCount(parser.depth - 1) until parser.getNamespaceCount(parser.depth)) {
            element.setPrefix(parser.getNamespacePrefix(i), parser.getNamespaceUri(i))
        }
        for (i in 0 until parser.attributeCount) {
            element.setAttribute(
                parser.getAttributeNamespace(i).orEmpty(),
                parser.getAttributeName(i),
                parser.getAttributeValue(i)
            )
        }
        return element
    }

    private fun firstCharacter(bytes: ByteArray): Int {
        val mark =
            bytes.size >= 3 && bytes[0] == 0xEF.toByte() && bytes[1] == 0xBB.toByte() && bytes[2] == 0xBF.toByte()
        var at = if (mark) 3 else 0
        while (at < bytes.size && bytes[at].toInt().toChar() in " \n\r\t") at++
        return at
    }

    fun escape(text: String, into: StringBuilder) {
        for (c in text) {
            when (c) {
                '&' -> into.append("&amp;")

                '<' -> into.append("&lt;")

                '>' -> into.append("&gt;")

                // A plain one would be read back as a line feed.
                '\r' -> into.append("&#13;")

                else -> into.append(c)
            }
        }
    }

    fun escapeAttribute(text: String, into: StringBuilder) {
        val start = into.length
        escape(text, into)
        for (at in into.length - 1 downTo start) {
            when (into[at]) {
                '"' -> into.replace(at, at + 1, "&quot;")
                '\n' -> into.replace(at, at + 1, "&#10;")
                '\t' -> into.replace(at, at + 1, "&#9;")
            }
        }
    }

    /**
     * Text as it is stored: in the one form in which text is kept, without characters XML 1.0 has no way to write,
     * because a record holding one could never be read again.
     */
    fun clean(text: String): String = composed(if (text.all(::isPlain)) text else withoutForbidden(text))

    private fun isPlain(c: Char): Boolean = (c >= ' ' || c in "\t\n\r") && !c.isSurrogate() && c < '\uFFFE'

    private fun withoutForbidden(text: String): String = buildString(text.length) {
        var at = 0
        while (at < text.length) {
            val c = text[at]
            if (c.isHighSurrogate() && at + 1 < text.length && text[at + 1].isLowSurrogate()) {
                append(c).append(text[at + 1])
                at++
            } else if (isPlain(c)) {
                append(c)
            }
            at++
        }
    }
}

/** The elements directly inside this one. */
internal val Element.elements: List<Element>
    get() {
        val found = ArrayList<Element>()
        for (i in 0 until childCount) if (getType(i) == Node.ELEMENT) found.add(getElement(i))
        return found
    }

internal fun Element.elementsNamed(name: String): List<Element> = elements.filter { it.name == name }

internal fun Element.first(name: String): Element? = elements.firstOrNull { it.name == name }

/** This element's text and that of everything inside it. */
internal val Element.words: String
    get() {
        val single = if (childCount == 1 && getType(0) == Node.TEXT) getText(0) else null
        return single ?: buildString { addWordsOf(this@words, this) }
    }

private fun addWordsOf(element: Element, into: StringBuilder) {
    for (i in 0 until element.childCount) {
        when (element.getType(i)) {
            Node.ELEMENT -> addWordsOf(element.getElement(i), into)
            Node.TEXT -> into.append(element.getText(i))
        }
    }
}

/** An attribute without a namespace, or in [namespace]. */
internal fun Element.attribute(name: String, namespace: String = ""): String? = getAttributeValue(namespace, name)

/** As [attribute], without spaces around it; null when nothing is left. */
internal fun Element.setting(name: String, namespace: String = ""): String? =
    getAttributeValue(namespace, name)?.trim()?.ifEmpty { null }

/** Everything inside this element, in the order of the file. */
internal fun Element.everythingInside(): List<Element> {
    val found = ArrayList<Element>()

    fun visit(parent: Element) {
        for (child in parent.elements) {
            found.add(child)
            visit(child)
        }
    }
    visit(this)
    return found
}

private fun Node.placeOf(child: Element): Int = (0 until childCount).first { getChild(it) === child }

internal fun Element.remove() {
    parent.removeChild(parent.placeOf(this))
}

internal fun Element.replaceWith(other: Element) {
    val around = parent
    val at = around.placeOf(this)
    around.removeChild(at)
    around.addChild(at, Node.ELEMENT, other)
}

internal fun Element.addAfter(other: Element) {
    parent.addChild(parent.placeOf(this) + 1, Node.ELEMENT, other)
}

/** The same element with another name, in the place of this one. */
internal fun Element.renamed(name: String): Element {
    val other = withoutContent()
    other.name = name
    for (i in 0 until childCount) other.addChild(getType(i), getChild(i))
    replaceWith(other)
    return other
}

/** A new element like this one, with nothing in it, and without the attributes that [leavesOut] names. */
internal fun Element.withoutContent(
    leavesOut: (namespace: String, name: String) -> Boolean = { _, _ -> false }
): Element {
    val other = Element()
    other.namespace = namespace
    other.name = name
    for (i in 0 until namespaceCount) other.setPrefix(getNamespacePrefix(i), getNamespaceUri(i))
    for (i in 0 until attributeCount) {
        if (leavesOut(getAttributeNamespace(i).orEmpty(), getAttributeName(i))) continue
        other.setAttribute(getAttributeNamespace(i), getAttributeName(i), getAttributeValue(i))
    }
    return other
}

internal fun newElement(name: String, vararg attributes: Pair<String, String>): Element {
    val element = Element()
    element.namespace = XFORMS
    element.name = name
    for ((key, value) in attributes) element.setAttribute("", key, value)
    return element
}
