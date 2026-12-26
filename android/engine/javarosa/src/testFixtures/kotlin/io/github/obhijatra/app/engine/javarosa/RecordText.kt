// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import java.io.StringReader
import javax.xml.parsers.DocumentBuilderFactory
import org.w3c.dom.Element
import org.w3c.dom.Node
import org.xml.sax.InputSource

/** Reads finished records with another XML reader than the engine's, without regard to prefixes. */
internal object RecordText {
    fun root(xml: String): Element {
        check(xml.isNotEmpty()) { "nothing was finalised" }
        val factory = DocumentBuilderFactory.newInstance()
        factory.isNamespaceAware = true
        return factory.newDocumentBuilder().parse(InputSource(StringReader(xml))).documentElement
    }

    private val Element.elements: List<Element>
        get() = (0 until childNodes.length).map(childNodes::item).filter {
            it.nodeType == Node.ELEMENT_NODE
        }.map { it as Element }

    /** The text at `/data/hh[2]/name` or `/data/meta/entity/@id`; null when there is no such element. */
    fun at(xml: String, path: String): String? {
        var at = root(xml)
        val steps = path.split('/').drop(1)
        if (steps[0] != at.localName) return null
        for (step in steps.drop(1)) {
            if (step.startsWith('@')) return at.getAttributeNode(step.substring(1))?.value
            val position = step.substringAfter('[', "1]").removeSuffix("]").toInt()
            at = at.elements.filter { it.localName == step.substringBefore('[') }.getOrNull(position - 1) ?: return null
        }
        return if (at.elements.isNotEmpty()) "…" else at.textContent
    }

    /** Names and text only; `*` in [expected] stands for any text. */
    fun mustBe(actual: String, expected: String) {
        val pattern = outline(root(expected)).split('*').joinToString("[^<>\"]+", transform = Regex::escape)
        val found = outline(root(actual))
        check(Regex(pattern).matches(found)) { "the record is\n$found\nnot\n${outline(root(expected))}" }
    }

    private fun outline(element: Element): String {
        val attributes = (0 until element.attributes.length).map(element.attributes::item)
            .filter { it.namespaceURI != "http://www.w3.org/2000/xmlns/" }
            .map { " ${it.localName}=\"${it.nodeValue}\"" }
            .sorted()
            .joinToString("")
        val inside = element.elements.ifEmpty { null }?.joinToString("", transform = ::outline) ?: element.textContent
        return "<${element.localName}$attributes>$inside</>"
    }
}
