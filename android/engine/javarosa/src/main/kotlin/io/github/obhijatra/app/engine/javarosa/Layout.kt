// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Appearance
import io.github.obhijatra.app.engine.api.QuestionSettings
import io.github.obhijatra.app.engine.api.QuestionType

/**
 * One element of the form's body. The engine arranges its nodes by the data model; people see them in the order and
 * grouping of the body, so that is what pages and the outline are built from.
 */
internal sealed class LayoutItem {
    /** Empty for a group that only holds things together on the screen. */
    abstract val ref: String
    abstract val appearance: Appearance
    abstract val label: Phrase?
    abstract val section: Int?
    abstract val children: List<LayoutItem>

    val field: String by lazy(LazyThreadSafetyMode.NONE) { Places.field(ref) }
}

internal class GroupItem(
    override val ref: String,
    override val appearance: Appearance,
    override val label: Phrase?,
    override val section: Int?,
    override val children: List<LayoutItem>
) : LayoutItem()

internal class RepeatItem(
    override val ref: String,
    override val appearance: Appearance,
    override val label: Phrase?,
    override val section: Int?,
    override val children: List<LayoutItem>,
    /** What the number of entries follows, if the form says so. */
    val count: GuardedRule?,
    /** The form says that people cannot add or remove entries. */
    val isFixed: Boolean
) : LayoutItem() {
    val name: String = ref.substringAfterLast('/')
}

internal class QuestionItem(
    override val ref: String,
    override val appearance: Appearance,
    override val label: Phrase?,
    override val section: Int?,
    /** Its number within the section; null for a note and for the heading of a table. */
    val question: Int?,
    val type: QuestionType,
    val settings: QuestionSettings,
    val hint: Phrase?,
    val choices: ChoiceSource?,
    /** Read-only whatever the answers are: something to read. */
    val isNote: Boolean
) : LayoutItem() {
    override val children: List<LayoutItem> get() = emptyList()
}

internal fun List<LayoutItem>.all(): Sequence<LayoutItem> = asSequence().flatMap { sequenceOf(it) + it.children.all() }
