// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import org.kxml2.kdom.Element
import org.kxml2.kdom.Node

/**
 * The empty record of a form as the engine has to have it: every repeat with a template (`jr:template`), from which new
 * entries are made, and that of a repeat within another inside the template of the other. The tools that make forms
 * write it so. A form written by hand can lack them or have them elsewhere: then the first entry in the form serves as
 * the template, without its values but with the entries that it has within it, and a template inside an entry is an
 * entry there, as in the browser app. The engine by itself leaves out the entries within, or refuses the form.
 */
internal class EmptyRecord(private val root: Element, private val repeats: Set<String>) {
    private val templates = HashMap<String, Element>()
    private val firstEntries = HashMap<String, Element>()

    fun completed(): Element {
        val path = "/${root.name}"
        collect(root, path)
        return copy(root, path, isEntry = false, hasValues = true)
    }

    private fun collect(element: Element, path: String) {
        if (path in repeats) (if (element.isTemplate) templates else firstEntries).putIfAbsent(path, element)
        for (child in element.elements) collect(child, "$path/${child.name}")
    }

    private val Element.isTemplate: Boolean get() = attribute(TEMPLATE, JAVAROSA) != null

    /** An entry, and all that is in it, has no templates: the engine takes them from the template around it. */
    private fun copy(from: Element, path: String, isEntry: Boolean, hasValues: Boolean): Element {
        val copy = from.withoutContent { namespace, name -> namespace == JAVAROSA && name == TEMPLATE }
        val lacking = if (isEntry) mutableSetOf() else repeats.filterTo(LinkedHashSet()) { parentOf(it) == path }
        val seen = HashSet<String>()

        fun addTemplate(repeat: String) {
            if (lacking.remove(repeat)) templateOf(repeat, hasValues)?.let { copy.addChild(Node.ELEMENT, it) }
        }
        for (i in 0 until from.childCount) {
            if (from.getType(i) != Node.ELEMENT) {
                if (hasValues) copy.addChild(from.getType(i), from.getChild(i))
                continue
            }
            val child = from.getElement(i)
            val place = "$path/${child.name}"
            addTemplate(place)
            if (place in repeats && child.isTemplate && !isEntry) continue
            // A group that is there several times has the templates once, or they would multiply with every level.
            val isAgain = !seen.add(child.name)
            copy.addChild(Node.ELEMENT, copy(child, place, isEntry || isAgain || place in repeats, hasValues))
        }
        lacking.toList().forEach(::addTemplate)
        return copy
    }

    private fun templateOf(repeat: String, hasValues: Boolean): Element? {
        val written = templates[repeat]
        val from = written ?: firstEntries[repeat] ?: return null
        return copy(from, repeat, isEntry = false, hasValues = hasValues && written != null)
            .also { it.setAttribute(JAVAROSA, TEMPLATE, "") }
    }

    private fun parentOf(path: String): String = path.substringBeforeLast('/')

    private companion object {
        const val TEMPLATE = "template"
    }
}
