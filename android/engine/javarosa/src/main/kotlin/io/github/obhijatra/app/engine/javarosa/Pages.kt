// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.FormLayout
import io.github.obhijatra.app.engine.api.PageKind

/** One screen: a question or note, a field list, the overview of a repeat, or the whole form. */
internal class LivePage(val kind: PageKind, val node: LiveNode?, val trail: List<LiveNode>) {
    /** The entries of repeats that this page is in, the innermost first. */
    val entries: List<LiveEntry>
        get() = (if (node is LiveEntry) trail + node else trail).filterIsInstance<LiveEntry>().reversed()

    fun isWithin(node: LiveNode): Boolean = trail.any { it === node }

    fun isVisible(canWrite: Boolean): Boolean = when (node) {
        null -> true
        is LiveEntry -> node.isRelevant && node.children.any { it.isVisible(canWrite) }
        else -> node.isVisible(canWrite)
    }
}

/** The form as a row of screens, by the rules of ODK Collect: one question at a time, field lists together. */
internal class Pages(
    private val tree: LiveTree,
    private val layout: FormLayout,
    private val canWrite: Boolean,
    /** Rises whenever pages may have come or gone. */
    private val changes: () -> Int
) {
    private val made = HashMap<LiveNode, LivePage>()
    private val whole = LivePage(PageKind.FORM, null, emptyList())
    private var laidAt = -1
    private var possible: List<LivePage> = emptyList()
    private var visible: List<LivePage> = emptyList()
    private var places: Map<LivePage, Int> = emptyMap()

    /** Where the person went. That page can be gone by now. */
    private var at: LivePage? = all().firstOrNull()

    /** The pages that apply now. */
    fun all(): List<LivePage> {
        if (laidAt != changes()) lay()
        return visible
    }

    /** Null at the end of the form. */
    fun current(): LivePage? {
        val all = all()
        val page = at ?: return null
        // If it comes back, the person is there again.
        return if (page in places) page else closestTo(page, all)
    }

    /** Counted from 0; the number of pages at the end of the form. */
    fun place(page: LivePage?): Int = page?.let(places::get) ?: all().size

    private fun lay() {
        laidAt = changes()
        val pages = ArrayList<LivePage>()
        if (layout == FormLayout.SINGLE) pages.add(whole) else lay(tree.nodes, emptyList(), pages)
        possible = pages
        visible = pages.filter { it.isVisible(canWrite) }
        places = visible.withIndex().associateTo(HashMap(visible.size * 2)) { (i, page) -> page to i }
    }

    private fun lay(nodes: List<LiveNode>, trail: List<LiveNode>, pages: MutableList<LivePage>) {
        for (node in nodes) {
            when (node) {
                is LiveRepeat -> {
                    pages.add(pageFor(PageKind.REPEAT, node, trail))
                    for (entry in node.entries) {
                        if (node.item.appearance.fieldList) {
                            pages.add(pageFor(PageKind.GROUP, entry, trail + node))
                        } else {
                            lay(entry.children, trail + node + entry, pages)
                        }
                    }
                }

                is LiveGroup ->
                    if (node.item.appearance.fieldList) {
                        pages.add(pageFor(PageKind.GROUP, node, trail))
                    } else {
                        lay(node.children, trail + node, pages)
                    }

                else -> pages.add(pageFor(PageKind.QUESTION, node, trail))
            }
        }
    }

    private fun pageFor(kind: PageKind, node: LiveNode, trail: List<LiveNode>): LivePage =
        made.getOrPut(node) { LivePage(kind, node, trail) }

    /** Where to stand when the page someone was on no longer applies or is gone. */
    private fun closestTo(gone: LivePage, all: List<LivePage>): LivePage? {
        val index = possible.indexOfFirst { it === gone }
        if (index < 0) {
            val overview = gone.trail.reversed().filterIsInstance<LiveRepeat>().firstNotNullOfOrNull { repeat ->
                made[repeat]?.takeIf { it in places }
            }
            return overview ?: all.firstOrNull()
        }
        return possible.drop(index + 1).firstOrNull { it in places } ?: possible.take(index).lastOrNull { it in places }
    }

    /** The page after this one, past the entries of [leave] when it is their overview. */
    fun after(page: LivePage, leave: LiveRepeat?): LivePage? {
        val skips = page.kind == PageKind.REPEAT && page.node === leave
        val all = all()
        for (i in place(page) + 1 until all.size) if (!skips || leave == null || !all[i].isWithin(leave)) return all[i]
        return null
    }

    /** The innermost repeat whose last entry ends with this page and that was not answered with "no" yet. */
    fun offersAnother(page: LivePage, next: LivePage?, leave: LiveRepeat?): LiveRepeat? {
        if (page.kind == PageKind.REPEAT && page.node === leave) return null
        val ended = page.entries.filter { next?.isWithin(it.repeat) != true }
        val from = ended.indexOfFirst { it.repeat === leave } + 1
        return ended.drop(from)
            .firstOrNull { it.repeat.canChange(canWrite) && it === it.repeat.entries.lastOrNull() }
            ?.repeat
    }

    fun before(page: LivePage?): LivePage? = all().getOrNull(place(page) - 1)

    fun goTo(page: LivePage?) {
        at = page
    }

    /** The page that a node is on now. For a group or entry that is spread over pages, the first of them. */
    fun pageOf(node: LiveNode): LivePage? {
        all()
        if (layout == FormLayout.SINGLE) return whole.takeIf { node.isRelevant }
        made[node]?.takeIf { it in places }?.let { return it }
        for (around in generateSequence(node.parent) { it.parent }) {
            val page = made[around] ?: continue
            if (page.kind == PageKind.GROUP && page in places) return page
        }
        return firstWithin(node)
    }

    private fun firstWithin(node: LiveNode): LivePage? =
        node.children.firstNotNullOfOrNull { child -> made[child]?.takeIf { it in places } ?: firstWithin(child) }
}
