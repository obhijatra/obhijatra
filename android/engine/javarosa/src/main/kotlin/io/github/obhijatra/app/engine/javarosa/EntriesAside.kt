// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import java.util.IdentityHashMap
import org.javarosa.core.model.Constants
import org.javarosa.core.model.instance.TreeElement

/**
 * Entries that were taken out because the number asked for went down, by the node that they stood in and the name of
 * their repeat. They are no part of the record, but a draft holds them, or closing the app would lose what is in them.
 */
internal class EntriesAside {
    private val byParent = IdentityHashMap<TreeElement, MutableMap<String, List<TreeElement>>>()

    /** What narrowed the lists down from which answers were taken, for those that wait here or do not apply. */
    val narrowed = IdentityHashMap<TreeElement, Narrowing>()

    fun put(parent: TreeElement, repeat: String, entries: List<TreeElement>) {
        if (entries.isNotEmpty()) byParent.getOrPut(parent, ::LinkedHashMap)[repeat] = entries
    }

    fun of(parent: TreeElement): Map<String, List<TreeElement>> = byParent[parent].orEmpty()

    fun of(parent: TreeElement, repeat: String): List<TreeElement> = of(parent)[repeat].orEmpty()

    /** The fields in them that are for a file. */
    fun files(): List<TreeElement> = byParent.values.flatMap { it.values.flatten() }.flatMap(::filesIn)

    private fun filesIn(node: TreeElement): List<TreeElement> = when {
        !node.isLeaf -> Entries.childrenOf(node).flatMap(::filesIn)
        node.dataType == Constants.DATATYPE_BINARY -> listOf(node)
        else -> emptyList()
    }

    companion object {
        /** In a draft they stand in an element of this name, first in the node that they belong to. */
        const val NAME = "aside"
        const val NAMESPACE = "urn:obhijatra:draft"

        /** An attribute of an answer in such an entry, or of one that does not apply. */
        const val NARROWED = "narrowed"
    }
}
