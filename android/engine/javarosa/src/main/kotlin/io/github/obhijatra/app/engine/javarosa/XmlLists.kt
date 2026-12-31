// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import org.javarosa.core.model.data.StringData
import org.javarosa.core.model.instance.TreeElement
import org.kxml2.kdom.Element

/** Lists in XML, from a file or from the form itself, for the form engine. */
internal object XmlLists {
    /**
     * Nearly every list is `<root><item><name>…</name><label>…</label></item>…</root>`, and becomes a [ListTable].
     * Any other is taken as it stands.
     */
    fun rootOf(root: Element): TreeElement {
        val rows = root.elements
        return if (isTable(rows)) tableOf(rows).asRoot(root.name, rows[0].name) else treeOf(root, 0)
    }

    private fun isTable(rows: List<Element>): Boolean = rows.isNotEmpty() && rows.all { row ->
        val cells = row.elements
        row.name == rows[0].name &&
            row.attributeCount == 0 &&
            cells.isNotEmpty() &&
            cells.all { it.attributeCount == 0 && it.elements.isEmpty() } &&
            cells.distinctBy { it.name }.size == cells.size
    }

    private fun tableOf(rows: List<Element>): ListTable {
        val columns = LinkedHashMap<String, Int>()
        for (row in rows) for (cell in row.elements) columns.putIfAbsent(cell.name, columns.size)
        val texts = rows.map { row ->
            val cells = Array(columns.size) { "" }
            for (cell in row.elements) cells[columns.getValue(cell.name)] = cell.words.trim()
            cells
        }
        return ListTable(columns.keys.toList(), texts)
    }

    /** Any piece of XML as nodes of the form engine; also the record that `last-saved` refers to. */
    fun treeOf(element: Element, position: Int): TreeElement {
        val node = TreeElement(element.name, position)
        for (i in 0 until element.attributeCount) {
            node.setAttribute(
                element.getAttributeNamespace(i),
                element.getAttributeName(i),
                element.getAttributeValue(i)
            )
        }
        val counts = HashMap<String, Int>()
        for (child in element.elements) {
            val at = counts.getOrDefault(child.name, 0)
            counts[child.name] = at + 1
            node.addChild(treeOf(child, at))
        }
        if (counts.isEmpty()) element.words.let { if (it.isNotEmpty()) node.value = StringData(it) }
        return node
    }
}
