// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import org.javarosa.core.model.instance.AbstractTreeElement
import org.javarosa.core.model.instance.TreeElement
import org.javarosa.core.model.instance.TreeReference

/**
 * The moment at which a record or entries begin and the form writes first answers into them. Nothing is hidden then:
 * questions that do not apply get theirs too, and rules read them, as in ODK Collect. What applies is decided
 * afterwards, without what is hidden.
 */
internal class Beginning(private val model: FormModel) {
    /** Runs [work] with everything in [parts] applying. True when something was hidden before, or would have been. */
    fun withNothingHidden(parts: List<TreeElement>, work: () -> Unit): Boolean {
        val watch = model.form.watch
        val hidden = parts.flatMap(::reveal)
        watch.hidesNothing = true
        watch.wouldHide = false
        try {
            work()
        } finally {
            watch.hidesNothing = false
            for (node in hidden) node.setRelevant(false)
        }
        return watch.wouldHide || hidden.isNotEmpty()
    }

    /** Gives the nodes that did not apply by themselves, and not only because of the one that they are in. */
    private fun reveal(part: TreeElement): List<TreeElement> {
        val hidden = ArrayList<TreeElement>()

        fun show(node: TreeElement) {
            if (node.isRelevant) return
            node.setRelevant(true)
            hidden.add(node)
        }

        fun showAll(node: TreeElement) {
            show(node)
            for (child in Entries.childrenOf(node)) if (child.mult != TreeReference.INDEX_TEMPLATE) showAll(child)
        }
        around(part).forEach(::show)
        showAll(part)
        return hidden
    }

    /** The nodes that [node] is in, the outermost first. */
    private fun around(node: TreeElement): List<TreeElement> = generateSequence(parentOf(node), ::parentOf)
        .toList()
        .asReversed()

    private fun parentOf(node: TreeElement): TreeElement? {
        val parent: AbstractTreeElement<*>? = node.parent
        return parent as? TreeElement
    }
}
