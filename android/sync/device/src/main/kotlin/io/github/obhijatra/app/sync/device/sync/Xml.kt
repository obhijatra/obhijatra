// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import java.io.IOException
import java.io.StringReader
import javax.xml.parsers.DocumentBuilderFactory
import javax.xml.parsers.ParserConfigurationException
import org.w3c.dom.Element
import org.w3c.dom.Node
import org.xml.sax.InputSource
import org.xml.sax.SAXException
import org.xml.sax.SAXParseException
import org.xml.sax.helpers.DefaultHandler

/** The same limits as the server applies when a form is published (contracts/xform-profile.md). */
private const val MOST_CHARACTERS = 20 * 1024 * 1024
private const val DEEPEST = 100

private val doctype = Regex("<!(?:DOCTYPE|ENTITY)", RegexOption.IGNORE_CASE)

/** Text that is not XML, or not XML that this app takes. */
internal class BadXmlException(reason: String, cause: Throwable? = null) : IOException(reason, cause)

/** Reads XML from outside: no document types, no more than 20 MB, no deeper than 100 levels. */
internal fun parseXml(text: String): Element {
    if (text.length > MOST_CHARACTERS) throw BadXmlException("too large")
    if (doctype.containsMatchIn(text)) throw BadXmlException("has a document type")
    val root = try {
        DocumentBuilderFactory.newInstance().run {
            isNamespaceAware = true
            newDocumentBuilder().run {
                setErrorHandler(Silent)
                parse(InputSource(StringReader(text.trimStart()))).documentElement
            }
        }
    } catch (e: SAXException) {
        throw BadXmlException("not XML", e)
    } catch (e: ParserConfigurationException) {
        throw BadXmlException("no parser", e)
    } catch (e: StackOverflowError) {
        // Android's parser calls itself for every level, so it gets here before the levels can be counted.
        throw BadXmlException("nested too deeply", e)
    }
    if (depthOf(root) > DEEPEST) throw BadXmlException("nested too deeply")
    return root
}

/** Without it, Java's parser writes to the error output. */
private object Silent : DefaultHandler() {
    override fun fatalError(e: SAXParseException) = throw e
}

/** Goes from one element to the next instead of calling itself: the text decides how deep it is. */
private fun depthOf(root: Element): Int {
    var depth = 1
    var deepest = 1
    var at: Node = root
    while (true) {
        val inside = at.firstChild
        if (inside != null) {
            at = inside
            if (inside is Element) deepest = maxOf(deepest, depth + 1)
            depth++
            continue
        }
        while (at !== root && at.nextSibling == null) {
            at = at.parentNode
            depth--
        }
        if (at === root) return deepest
        at = at.nextSibling
        if (at is Element) deepest = maxOf(deepest, depth)
    }
}

internal fun Element.elements(name: String? = null): List<Element> = buildList {
    var child = firstChild
    while (child != null) {
        if (child is Element && (name == null || child.localName == name)) add(child)
        child = child.nextSibling
    }
}

internal fun Element.element(name: String): Element? = elements(name).firstOrNull()
