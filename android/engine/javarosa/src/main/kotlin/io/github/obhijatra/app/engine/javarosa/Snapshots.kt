// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.Choice
import io.github.obhijatra.app.engine.api.EntryNode
import io.github.obhijatra.app.engine.api.FormNode
import io.github.obhijatra.app.engine.api.GroupNode
import io.github.obhijatra.app.engine.api.Heading
import io.github.obhijatra.app.engine.api.NodeKind
import io.github.obhijatra.app.engine.api.NoteNode
import io.github.obhijatra.app.engine.api.QuestionNode
import io.github.obhijatra.app.engine.api.QuestionSettings
import io.github.obhijatra.app.engine.api.QuestionType
import io.github.obhijatra.app.engine.api.RangeTick
import io.github.obhijatra.app.engine.api.RepeatNode
import io.github.obhijatra.app.engine.api.Text
import org.javarosa.core.model.instance.TreeReference

/** Makes what the screens get: the state of the form at one moment, which nothing changes afterwards. */
internal class Snapshots(
    private val model: FormModel,
    private val wordings: Wordings,
    private val judgement: Judgement,
    private val choices: OfferedChoices,
    private val files: RecordFiles,
    private val canWrite: Boolean
) {
    private val places = model.form.watch.places

    fun of(nodes: List<LiveNode>): List<FormNode> = nodes.map(::of)

    /** The node with everything in it. */
    fun of(node: LiveNode): FormNode = when (node) {
        is LiveGroup -> GroupNode(
            node.id, pathOf(node), node.item.field, labelOf(node), node.item.appearance,
            node.isRelevant, node.isVisible(canWrite), wordings.media(node.item.label), of(node.children)
        )

        is LiveRepeat -> repeat(node, node.entries.map { entry(it, of(it.children)) })

        is LiveEntry -> entry(node, of(node.children))

        is LiveQuestion -> if (node.item.isNote) note(node) else question(node)
    }

    /** A repeat with its entries, but not what is in them. */
    fun overview(node: LiveRepeat): RepeatNode = repeat(node, node.entries.map { entry(it, null) })

    private fun repeat(node: LiveRepeat, entries: List<EntryNode>) = RepeatNode(
        node.id, pathOf(node), node.item.field, labelOf(node), node.item.appearance,
        node.isRelevant, node.isVisible(canWrite), wordings.media(node.item.label), entries,
        node.canChange(canWrite), node.aside.count(LiveEntry::hasAnswers)
    )

    private fun entry(node: LiveEntry, children: List<FormNode>?) = EntryNode(
        node.id, pathOf(node), node.item.field, labelOf(node), node.item.appearance,
        node.isRelevant, node.isVisible(canWrite), node.repeat.id, node.position, children
    )

    private fun note(node: LiveQuestion) = NoteNode(
        node.id, pathOf(node), node.item.field, labelOf(node), node.item.appearance,
        node.isRelevant, node.isVisible(canWrite), wordings.media(node.item.label),
        wordings.text(node.item.hint, node.element.ref), wordings.guidance(node.item.hint, node.element.ref),
        if (node.isRelevant) Values.inRules(node.element).ifEmpty { null } else null
    )

    private fun question(node: LiveQuestion): QuestionNode {
        val problem = judgement.problemOf(node)
        val written = writtenIn(node)
        val type = node.item.type
        return QuestionNode(
            id = node.id,
            path = pathOf(node),
            field = node.item.field,
            label = labelOf(node),
            appearance = node.item.appearance,
            isRelevant = node.isRelevant,
            isVisible = node.isVisible(canWrite),
            media = wordings.media(node.item.label),
            hint = wordings.text(node.item.hint, node.element.ref),
            guidance = wordings.guidance(node.item.hint, node.element.ref),
            type = type,
            settings = settingsOf(node),
            isReadOnly = isReadOnly(node),
            isRequired = node.element.isRequired,
            answer = if (type in FILES) files.find(written)?.let(Answer::File) else Answers.decode(type, written),
            written = written.ifEmpty { null },
            choices = if (type in LISTS) choicesOf(node) else emptyList(),
            problem = problem,
            error = problem.takeIf { node.isTold },
            status = judgement.statusOf(node, problem?.kind)
        )
    }

    private fun choicesOf(node: LiveQuestion): List<Choice> {
        val offered = choices.of(node.item, node.element).choices(wordings.language, node.element.ref)
        if (canWrite || node.item.type != QuestionType.RANK) return offered
        // What has joined the list since was not ranked.
        val ranked = Answers.valuesIn(writtenIn(node)).ifEmpty { return offered }.toSet()
        return offered.filter { it.value in ranked }
    }

    /** What is in a field that does not apply is no answer, though it is kept. */
    private fun writtenIn(node: LiveQuestion): String = if (node.isRelevant) Values.written(node.element) else ""

    fun isReadOnly(node: LiveQuestion): Boolean = !canWrite || !node.element.isEnabled

    private fun settingsOf(node: LiveQuestion): QuestionSettings {
        val settings = node.item.settings
        val range = settings.range
        if (range == null || node.item.choices == null) return settings
        val ticks = choicesOf(node)
            .mapNotNull { choice -> choice.value.toDoubleOrNull()?.let { RangeTick(it, choice.label) } }
        return settings.copy(range = range.copy(ticks = ticks))
    }

    fun labelOf(node: LiveNode): Text? = wordings.text(node.item.label, placeOf(node))

    /** Where the values in a label are looked up. */
    private fun placeOf(node: LiveNode): TreeReference = when (node) {
        // Not in the first entry, or its name would stand over all of them.
        is LiveRepeat -> node.container.ref.extendRef(node.item.name, TreeReference.INDEX_TEMPLATE)

        else -> node.element?.ref ?: node.parent?.let(::placeOf) ?: model.root.ref
    }

    /** A group that is only words on a screen has the path of what is first in it. */
    fun pathOf(node: LiveNode): String = when (node) {
        is LiveRepeat -> "${places.path(node.container.ref)}/${node.item.name}"
        else -> node.element?.let { places.path(it.ref) } ?: node.children.firstOrNull()?.let(::pathOf).orEmpty()
    }

    fun headingOf(node: LiveNode) =
        Heading(node.id, kindOf(node), pathOf(node), labelOf(node), (node as? LiveEntry)?.position)

    fun kindOf(node: LiveNode): NodeKind = when (node) {
        is LiveGroup -> NodeKind.GROUP
        is LiveRepeat -> NodeKind.REPEAT
        is LiveEntry -> NodeKind.ENTRY
        is LiveQuestion -> if (node.item.isNote) NodeKind.NOTE else NodeKind.QUESTION
    }

    companion object {
        val FILES = setOf(QuestionType.IMAGE, QuestionType.AUDIO, QuestionType.VIDEO, QuestionType.FILE)
        private val LISTS = setOf(QuestionType.SELECT_ONE, QuestionType.SELECT_MULTIPLE, QuestionType.RANK)
    }
}
