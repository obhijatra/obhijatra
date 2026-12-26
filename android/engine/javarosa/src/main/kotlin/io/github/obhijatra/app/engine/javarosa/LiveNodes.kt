// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.NodeId
import org.javarosa.core.model.instance.TreeElement
import org.javarosa.core.model.instance.TreeReference

/** A part of the form as a person sees it, with its place in the record. It is the same one as long as it exists. */
internal sealed class LiveNode(val id: NodeId, val parent: LiveNode?) {
    abstract val item: LayoutItem

    /** Null for a group that only holds things together on the screen. */
    abstract val element: TreeElement?
    abstract val children: List<LiveNode>

    open val isRelevant: Boolean get() = element?.isRelevant ?: parent?.isRelevant ?: true

    /** False once the entry it is in was taken out. */
    open val isThere: Boolean get() = parent?.isThere ?: true

    abstract fun isVisible(canWrite: Boolean): Boolean
}

internal class LiveGroup(
    id: NodeId,
    parent: LiveNode?,
    override val item: GroupItem,
    override val element: TreeElement?
) : LiveNode(id, parent) {
    override var children: List<LiveNode> = emptyList()

    override fun isVisible(canWrite: Boolean): Boolean = isRelevant && children.any { it.isVisible(canWrite) }
}

internal class LiveRepeat(
    id: NodeId,
    parent: LiveNode?,
    override val item: RepeatItem,
    /** The node that the entries are in. */
    val container: TreeElement,
    private val appliesWithoutEntries: (LiveRepeat) -> Boolean
) : LiveNode(id, parent) {
    override val element: TreeElement? get() = null
    val entries = ArrayList<LiveEntry>()

    /** Entries taken out because the number asked for went down, the first one first. */
    var aside: List<LiveEntry> = emptyList()

    override val children: List<LiveNode> get() = entries

    val ref: TreeReference get() = container.ref.extendRef(item.name, 0)

    override val isRelevant: Boolean
        get() = container.isRelevant &&
            if (entries.isEmpty()) appliesWithoutEntries(this) else entries.any { it.element.isRelevant }

    fun canChange(canWrite: Boolean): Boolean = canWrite && item.count == null && !item.isFixed

    override fun isVisible(canWrite: Boolean): Boolean = isRelevant && (canChange(canWrite) || entries.isNotEmpty())
}

internal class LiveEntry(
    id: NodeId,
    val repeat: LiveRepeat,
    override val element: TreeElement,
    build: (LiveEntry) -> List<LiveNode>
) : LiveNode(id, repeat) {
    override val item: RepeatItem get() = repeat.item

    /** Made when first asked for: most entries of a long repeat are never looked into. */
    override val children: List<LiveNode> by lazy(LazyThreadSafetyMode.NONE) { build(this) }

    var isTakenOut = false

    /** It was set aside when the draft was opened: its answers have not been in this record yet. */
    var isFromDraft = false
    override val isThere: Boolean get() = !isTakenOut && repeat.isThere

    /** 1 for the first. */
    val position: Int get() = element.mult + 1

    override fun isVisible(canWrite: Boolean): Boolean = isRelevant

    /** Whether a person has answered anything in it. */
    fun hasAnswers(): Boolean = children.any(::isAnswered)

    private fun isAnswered(node: LiveNode): Boolean = when (node) {
        is LiveQuestion -> !node.item.isNote && Values.written(node.element).isNotEmpty()
        else -> node.children.any(::isAnswered)
    }
}

/** A question or a note. */
internal class LiveQuestion(
    id: NodeId,
    parent: LiveNode?,
    override val item: QuestionItem,
    override val element: TreeElement
) : LiveNode(id, parent) {
    /** The person has been told what is wrong with the answer. */
    var isTold = false

    override val children: List<LiveNode> get() = emptyList()

    override fun isVisible(canWrite: Boolean): Boolean = isRelevant
}

internal fun Iterable<LiveNode>.everything(): Sequence<LiveNode> =
    asSequence().flatMap { sequenceOf(it) + it.children.everything() }

/** All parts of the form of one session, in the order and grouping of the form's body. */
internal class LiveTree(private val model: FormModel, private val aside: EntriesAside) {
    /** The nodes of the record by their place in the form, from one entry of a repeat outwards. */
    private class Scope(val ref: String, val element: TreeElement, val outer: Scope?) {
        fun find(ref: String): TreeElement? {
            if (!ref.startsWith("${this.ref}/")) return if (ref == this.ref) element else outer?.find(ref)
            var node: TreeElement? = element
            for (step in ref.substring(this.ref.length + 1).split('/')) node = node?.getChild(step, 0)
            return node
        }
    }

    private val byId = HashMap<NodeId, LiveNode>()
    private val scopes = HashMap<LiveRepeat, Scope>()
    private var made = 0
    val nodes: List<LiveNode> =
        Scope("/${model.root.name}", model.root, null).let { build(model.form.layout, null, it) }

    fun find(id: NodeId): LiveNode? = byId[id]?.takeIf { it.isThere }

    private fun build(items: List<LayoutItem>, parent: LiveNode?, scope: Scope): List<LiveNode> =
        items.mapNotNull { build(it, parent, scope)?.also { node -> byId[node.id] = node } }

    private fun build(item: LayoutItem, parent: LiveNode?, scope: Scope): LiveNode? = when (item) {
        is GroupItem -> LiveGroup(newId(), parent, item, if (item.ref.isEmpty()) null else scope.find(item.ref))
            .also { it.children = build(item.children, it, scope) }

        is RepeatItem -> scope.find(item.ref.substringBeforeLast('/'))?.let { container ->
            val repeat = LiveRepeat(newId(), parent, item, container) { model.appliesWithoutEntries(it.ref) }
            scopes[repeat] = scope
            container.getChildrenWithName(item.name).mapTo(repeat.entries) { newEntry(repeat, it, scope) }
            repeat.aside = aside.of(container, item.name).map { element ->
                newEntry(repeat, element, scope).also {
                    it.isTakenOut = true
                    it.isFromDraft = true
                }
            }
            repeat
        }

        is QuestionItem -> scope.find(item.ref)?.let { LiveQuestion(newId(), parent, item, it) }
    }

    /** An entry that was added to the record. */
    fun entryFor(repeat: LiveRepeat, element: TreeElement): LiveEntry =
        newEntry(repeat, element, scopes.getValue(repeat))

    private fun newEntry(repeat: LiveRepeat, element: TreeElement, scope: Scope): LiveEntry {
        val entry = LiveEntry(newId(), repeat, element) { entry ->
            build(repeat.item.children, entry, Scope(repeat.item.ref, element, scope))
        }
        byId[entry.id] = entry
        return entry
    }

    private fun newId() = NodeId("n${++made}")
}
