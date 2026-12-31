// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import org.javarosa.core.model.data.StringData
import org.javarosa.core.model.instance.TreeElement
import org.javarosa.core.model.instance.TreeReference

/**
 * A list of the form: rows under named columns. It holds texts only. As ordinary nodes of the form engine a list of
 * 50,000 places would fill a phone's memory.
 */
internal class ListTable(val columns: List<String>, private val rows: List<Array<String>>) {
    private val places: Map<String, Int> = columns.withIndex().reversed().associate { (i, name) -> name to i }
    private val byKey = HashMap<Int, Map<String, Int>>()

    val size: Int get() = rows.size

    fun has(column: String): Boolean = column in places

    /** Empty when the row has nothing there. Null when there is no such column. */
    fun cell(row: Int, column: String): String? = places[column]?.let { rows[row].getOrElse(it) { "" } }

    fun rowAt(row: Int): Map<String, String> = object : AbstractMap<String, String>() {
        override val entries: Set<Map.Entry<String, String>>
            get() = columns.associateWith { cell(row, it).orEmpty() }.entries

        override fun get(key: String): String? = cell(row, key)
    }

    /** The cell in [column] of the first row that has [key] in [keyColumn]. */
    fun look(column: String, keyColumn: String, key: String): String? {
        val at = places[keyColumn] ?: return null
        val index = byKey.getOrPut(at) {
            val firstRows = HashMap<String, Int>(rows.size * 2)
            rows.forEachIndexed { i, row -> firstRows.putIfAbsent(row.getOrElse(at) { "" }, i) }
            firstRows
        }
        return index[key]?.let { cell(it, column) }
    }

    /** The same list with one column under another name. */
    fun renamed(from: String, to: String): ListTable = ListTable(columns.map { if (it == from) to else it }, rows)

    /** The same list between other rows, given as column and text. */
    fun between(before: List<Map<String, String>>, after: List<Map<String, String>>): ListTable {
        fun rowsOf(given: List<Map<String, String>>) =
            given.map { row -> Array(columns.size) { row[columns[it]].orEmpty() } }
        return ListTable(columns, rowsOf(before) + rows + rowsOf(after))
    }

    /** The list as the form engine wants to see it: `/root/item`. */
    fun asRoot(rootName: String = "root", rowName: String = "item"): TreeElement {
        val root = TableRoot(this, rootName)
        for (i in rows.indices) root.addChild(RowElement(this, i, rowName))
        return root
    }
}

/** The root of a list that is rows and columns. */
internal class TableRoot(val table: ListTable, name: String) : TreeElement(name, 0)

/** One row of a list. Its cells become nodes only while a rule looks at them. */
internal class RowElement(val table: ListTable, val row: Int, name: String) : TreeElement(name, row) {
    private fun cellNode(column: String): TreeElement? {
        val text = table.cell(row, column) ?: return null
        val node = TreeElement(column, 0)
        node.setParent(this)
        node.instanceName = instanceName
        if (text.isNotEmpty()) node.value = StringData(text)
        return node
    }

    override fun isLeaf(): Boolean = false

    override fun hasChildren(): Boolean = table.columns.isNotEmpty()

    override fun getNumChildren(): Int = table.columns.size

    override fun getChildAt(i: Int): TreeElement? = cellNode(table.columns[i])

    override fun getChild(name: String, multiplicity: Int): TreeElement? =
        if (multiplicity == 0) cellNode(name) else null

    override fun getChildrenWithName(name: String): List<TreeElement> = if (name == TreeReference.NAME_WILDCARD) {
        table.columns.mapNotNull(::cellNode)
    } else {
        listOfNotNull(cellNode(name))
    }

    override fun getChildMultiplicity(name: String): Int = getChildrenWithName(name).size

    /** The cells are never kept, so there is nothing to forget. */
    override fun clearChildrenCaches() = Unit
}
