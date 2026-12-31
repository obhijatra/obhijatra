// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.api

/**
 * One record being filled in, changed or looked at.
 *
 * Moving and answering return the screen as it is afterwards. Only what stands on the page is worked out for it;
 * [outline], [summary], [problems] and [finalise] go through the whole form and are meant for when they are asked
 * for. If the coroutine that made a call is cancelled, the call may still have taken effect: ask for [screen].
 *
 * Every function throws a [FormException] when the engine cannot do what is asked; after [close] always with
 * [FormErrorCode.SESSION_CLOSED].
 */
interface FormSession : AutoCloseable {
    val mode: SessionMode

    suspend fun screen(): Screen

    /** Checks the page and goes on. [leave] answers "no" to adding another entry to that repeat. */
    suspend fun next(leave: NodeId? = null): Move

    /** Goes back without checking. Null on the first page, where nothing changes. */
    suspend fun previous(): Screen?

    /** Goes to a question, group or entry. No checks. Null when it does not apply now or does not exist. */
    suspend fun goTo(node: NodeId): Screen?

    /** Goes to a path (`/data/hh[2]/name`) or field (`hh/name`, its first one). No checks. */
    suspend fun goTo(path: String): Screen?

    /** Goes to the end of the form, where the person reviews and finalises. */
    suspend fun goToEnd(): Screen

    /**
     * Writes an answer; null takes it away.
     *
     * @throws FormException with [FormErrorCode.ANSWER_INVALID] when the question does not take such an answer.
     *   An answer that only breaks a rule of the form is kept, and is a [Problem] of the question.
     */
    suspend fun setAnswer(question: NodeId, answer: Answer?): Screen

    /** Shows this question's problem, if it has one. For leaving a field on a page with several. */
    suspend fun check(question: NodeId): Screen

    /** Adds an entry to a repeat, after the given one or at the end. */
    suspend fun addEntry(repeat: NodeId, after: NodeId? = null): EntryAdded

    suspend fun removeEntry(entry: NodeId): EntryRemoved

    /** Puts an entry back that was taken out, with its answers. */
    suspend fun putBack(removal: Removal): EntryAdded

    /** By name or language tag. A language that the form does not have changes nothing. */
    suspend fun setLanguage(name: String): Screen

    /** The node with everything in it, whether or not it applies now. */
    suspend fun node(id: NodeId): FormNode?

    /** As [node], by path (`/data/hh[2]/name`) or field (`hh/name`, its first one). */
    suspend fun find(path: String): FormNode?

    /** The pages that apply now, without the end of the form. */
    suspend fun pages(): List<PageRef>

    suspend fun outline(): List<OutlineItem>

    suspend fun summary(): Summary

    /** All problems in the form now, in its order, whether shown or not. */
    suspend fun problems(): List<FieldProblem>

    /**
     * Rules of the form that cannot be worked out with the answers of now. They keep nobody from finishing, and only
     * the form's owner can put them right. They are in [FinishedRecord.errors] too.
     */
    suspend fun ruleErrors(): List<CalculationError>

    /**
     * A name for a new photo, recording or other file of this record. Store the file under it, then pass it to
     * [setAnswer] as an [AnswerFile]. The person's own file names can repeat, and can tell too much.
     */
    fun newFileName(type: String, originalName: String? = null): String

    /** Puts a file in a field no question asks for, such as `meta/audit`. Null takes it out. */
    suspend fun attach(field: String, file: AnswerFile?)

    /**
     * Gives the form the place it takes without asking, when [Screen.wantsPlace] says so. Null when there is none:
     * refused, switched off or indoors. The field then stays empty.
     */
    suspend fun putPlace(place: GeoPoint?): Screen

    /** Everything needed to go on later. */
    suspend fun save(): Draft

    /** Checks the whole form and, if it is right, gives the record to send. */
    suspend fun finalise(): FinaliseResult

    /** Frees memory. The session cannot be used afterwards. May be called from any thread, more than once. */
    override fun close()
}

/**
 * [NEW]: a record from scratch, or from a draft. [EDIT]: a change to a finished record, which gets a new ID and
 * points to the old one. [VIEW]: a finished record that nothing can change. [PREVIEW]: as [NEW], to try a form.
 */
enum class SessionMode { NEW, EDIT, VIEW, PREVIEW }

/** [SCREENS]: one question at a time, field lists together. [SINGLE]: the whole form on one page, for reading. */
enum class FormLayout { SCREENS, SINGLE }

data class SessionOptions(
    val mode: SessionMode = SessionMode.NEW,
    /** What [FormSession.save] gave earlier: goes on from there, in every mode. */
    val draft: Draft? = null,
    /** A finished record, for [SessionMode.EDIT] and [SessionMode.VIEW]. */
    val record: SavedRecord? = null,
    val language: String? = null,
    /** What `username`, `email`, `phonenumber` and `deviceid` fields get. A form learns nothing else. */
    val user: UserDetails = UserDetails(),
    val device: String? = null,
    /** First answers for a new record, by field: `hh/village` to `North`. Written as in the ODK format. */
    val prefill: Map<String, String> = emptyMap(),
    val layout: FormLayout = FormLayout.SCREENS,
    /** The time in milliseconds, for the times written into the record. */
    val now: () -> Long = System::currentTimeMillis,
    /** Told what the person did, on a thread of the engine: be quick. */
    val onEvent: (SessionEvent) -> Unit = {}
) {
    /** Without the answers and the person's details, which must not end up in a log. */
    override fun toString(): String = "SessionOptions($mode, $layout)"
}

data class UserDetails(val name: String? = null, val email: String? = null, val phone: String? = null) {
    override fun toString(): String = "UserDetails(…)"
}

/** What the person did, for an audit log. No answers are in it, only that one changed. */
sealed interface SessionEvent {
    val at: Long

    data class Opened(override val at: Long, val mode: SessionMode) : SessionEvent

    /** [path] is null at the end of the form. */
    data class PageShown(override val at: Long, val path: String?) : SessionEvent

    data class LanguageSet(override val at: Long, val language: String) : SessionEvent

    data class Changed(override val at: Long, val path: String) : SessionEvent

    data class Added(override val at: Long, val path: String) : SessionEvent

    data class Removed(override val at: Long, val path: String) : SessionEvent

    data class ProblemsFound(override val at: Long, val count: Int) : SessionEvent

    data class Finalised(override val at: Long) : SessionEvent
}
