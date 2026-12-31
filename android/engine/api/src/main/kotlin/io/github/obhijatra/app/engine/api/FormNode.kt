// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.api

/** Names a node within its session. It stays the same when entries of a repeat come and go. */
@JvmInline
value class NodeId(val value: String)

/** A part of the form as it is now. */
sealed interface FormNode {
    val id: NodeId

    /** As the ODK format writes it, with positions: `/data/hh[2]/name`. */
    val path: String

    /** Without the root and positions, as the server names it: `hh/name`. */
    val field: String
    val label: Text?
    val appearance: Appearance
    val isRelevant: Boolean

    /** Relevant, and with something to show. */
    val isVisible: Boolean
}

data class GroupNode(
    override val id: NodeId,
    override val path: String,
    override val field: String,
    override val label: Text?,
    override val appearance: Appearance,
    override val isRelevant: Boolean,
    override val isVisible: Boolean,
    val media: Media,
    val children: List<FormNode>
) : FormNode

data class RepeatNode(
    override val id: NodeId,
    override val path: String,
    override val field: String,
    override val label: Text?,
    override val appearance: Appearance,
    override val isRelevant: Boolean,
    override val isVisible: Boolean,
    val media: Media,
    val entries: List<EntryNode>,
    /** False when the form fixes the number of entries, and when the record is only being looked at. */
    val canChange: Boolean,
    /** Entries taken out because the number asked for went down. They return if it goes up again. */
    val setAside: Int
) : FormNode

/** One entry of a repeat. */
data class EntryNode(
    override val id: NodeId,
    override val path: String,
    override val field: String,
    override val label: Text?,
    override val appearance: Appearance,
    override val isRelevant: Boolean,
    override val isVisible: Boolean,
    val repeat: NodeId,
    /** 1 for the first. */
    val position: Int,
    /**
     * Null in the overview of a repeat ([PageKind.REPEAT]), which can have hundreds of entries: ask for the ones
     * on the screen with [FormSession.node].
     */
    val children: List<FormNode>?
) : FormNode

/** Something to read, and perhaps a value that the form worked out. */
data class NoteNode(
    override val id: NodeId,
    override val path: String,
    override val field: String,
    override val label: Text?,
    override val appearance: Appearance,
    override val isRelevant: Boolean,
    override val isVisible: Boolean,
    val media: Media,
    val hint: Text?,
    val guidance: Text?,
    val value: String?
) : FormNode

data class QuestionNode(
    override val id: NodeId,
    override val path: String,
    override val field: String,
    override val label: Text?,
    override val appearance: Appearance,
    override val isRelevant: Boolean,
    override val isVisible: Boolean,
    val media: Media,
    val hint: Text?,
    val guidance: Text?,
    val type: QuestionType,
    val settings: QuestionSettings,
    val isReadOnly: Boolean,
    val isRequired: Boolean,
    val answer: Answer?,
    /** The answer as the record writes it; null without one, and while the question does not apply. */
    val written: String?,
    /** For [QuestionType.SELECT_ONE], [QuestionType.SELECT_MULTIPLE] and [QuestionType.RANK]; else empty. */
    val choices: List<Choice>,
    /** What is wrong with the answer at this moment, whether or not the person has been told. */
    val problem: Problem?,
    /** What to show: a problem found by moving on, by a check or at the end, until it is put right. */
    val error: Problem?,
    val status: QuestionStatus
) : FormNode {
    val isAnswered: Boolean get() = written != null
}

enum class QuestionStatus { ANSWERED, EMPTY, MISSING, PROBLEM }

data class Problem(
    val kind: ProblemKind,
    /** The form's own words; null when it has none and the app must say it. */
    val message: Text?
)

enum class ProblemKind { REQUIRED, CONSTRAINT }

data class Choice(
    val value: String,
    /** The code when the list has no words for it any more. */
    val label: Text,
    val media: Media,
    /** All columns of the choice list, such as `geometry`. */
    val properties: Map<String, String>,
    /** It is no longer in the list, and is offered because the record holds it. */
    val isGone: Boolean = false
)

/** Settings of single questions (XLSForm `parameters`); null where the form says nothing. */
data class QuestionSettings(
    val rows: Double? = null,
    val accuracyThreshold: Double? = null,
    val unacceptableAccuracyThreshold: Double? = null,
    val allowMockAccuracy: Boolean = false,
    val maxPixels: Double? = null,
    /** `voice-only`, `low`, `normal`, `external` for audio. */
    val quality: String? = null,
    val incremental: Boolean = false,
    /** `audio` or `video`. */
    val autoplay: String? = null,
    /** Media types for a file: `image/…`, `application/pdf,.docx`. */
    val accept: String? = null,
    val range: RangeSettings? = null
)

data class RangeSettings(
    val start: Double,
    val end: Double,
    val step: Double,
    val tickInterval: Double?,
    val placeholder: Double?,
    val ticks: List<RangeTick>
)

data class RangeTick(val value: Double, val label: Text)
