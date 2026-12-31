// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import org.javarosa.core.model.instance.TreeElement
import org.javarosa.core.model.instance.TreeReference

/**
 * Entries of a repeat in the engine's tree. Every node that can hold entries keeps the empty one (the template) as a
 * child at their place. The engine leaves it out of nested entries, and would then put new ones after everything else
 * in the record.
 */
internal object Entries {
    /** More than any real household or class. A slip of the finger must not freeze a phone. */
    const val MOST = 1000

    /** In all repeats together: those within others multiply, and a million entries fill any phone's memory. */
    const val MOST_IN_ALL = 10_000

    fun templateOf(parent: TreeElement, name: String): TreeElement? =
        parent.getChild(name, TreeReference.INDEX_TEMPLATE)

    fun copyOf(template: TreeElement, position: Int): TreeElement {
        val entry: TreeElement = template.deepCopy(true)
        entry.mult = position
        entry.clearChildrenCaches()
        return entry
    }

    fun childrenOf(node: TreeElement): List<TreeElement> = List(node.numChildren) { node.getChildAt(it) }

    /** Every field in [node], at any depth. */
    fun fieldsIn(node: TreeElement): List<TreeElement> =
        if (node.isLeaf) listOf(node) else childrenOf(node).flatMap(::fieldsIn)

    /** How many entries there are in [node], at any depth. */
    fun countIn(node: TreeElement): Int = childrenOf(node).sumOf { child ->
        if (child.isLeaf || child.mult == TreeReference.INDEX_TEMPLATE) return@sumOf 0
        countIn(child) + if (templateOf(node, child.name) == null) 0 else 1
    }

    /**
     * Gives [node] the empty entries that it lacks, at the place they have in [model], the empty record or entry. The
     * empty record is its own model: its first entries, also those in groups, get what the templates have.
     */
    fun complete(node: TreeElement, model: TreeElement) {
        val children = childrenOf(node)
        val byName = children.groupBy { it.name }
        val wanted = childrenOf(model).distinctBy { it.name }
        val lacks = wanted.any { templateOf(model, it.name) != null && templateOf(node, it.name) == null }
        if (lacks) {
            for (child in children) node.removeChild(child)
            for (name in wanted.map { it.name }) {
                templateOf(model, name)?.let { node.addChild(it.deepCopy(true)) }
                byName[name].orEmpty().filter { it.mult != TreeReference.INDEX_TEMPLATE }.forEach(node::addChild)
            }
        }
        for (child in childrenOf(node)) {
            if (child.mult == TreeReference.INDEX_TEMPLATE) continue
            val own = templateOf(model, child.name) ?: model.getChild(child.name, 0) ?: continue
            // A group around nothing but a repeat without entries looks like a question by itself.
            if (!own.isLeaf) complete(child, own)
        }
    }

    /** Puts these entries under [parent] in this order, in the place of those that are there. */
    fun arrange(parent: TreeElement, name: String, entries: List<TreeElement>) {
        parent.removeChildren(name)
        entries.forEachIndexed { i, entry ->
            if (entry.mult != i) {
                entry.mult = i
                entry.clearChildrenCaches()
            }
            parent.addChild(entry)
        }
    }
}
