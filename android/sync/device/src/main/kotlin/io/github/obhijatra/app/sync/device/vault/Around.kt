// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.sync.device.RecordProgress
import io.github.obhijatra.app.sync.device.sync.FormItem
import io.github.obhijatra.app.sync.device.sync.ProjectItem
import io.github.obhijatra.app.sync.device.sync.SubmissionItem

/** What has to be known besides the records themselves to say how they stand. */
internal class Around(
    private val known: OpenRecords,
    /** By record: how each that waits is getting on. */
    private val progress: Map<String, RecordProgress>,
    forms: List<FormItem>,
    projects: List<ProjectItem>
) {
    private val forms = forms.associateBy { it.id }

    /** Projects in which the person may correct any record. */
    private val editor = projects.filter { it.mayEdit }.map { it.id }.toSet()

    /** Says how each record of a group stands. The others outside of it make no difference to that. */
    fun summaries(group: List<KnownRecord>): List<RecordSummary> {
        val told = tell(group.map { it.row }, known::itemOf)
        // By the instance that is corrected: the records that do it, oldest first.
        val corrections = group.filter { it.replaces.isNotEmpty() }.sortedBy { it.row.createdAt }
            .groupBy({ it.replaces }, { it.row })
        val sent = group.count { it.row.state == RecordState.SENT }
        return group.map { summary(it, told[it.row.id], corrections[it.row.instance].orEmpty(), sent) }
    }

    private fun summary(record: KnownRecord, told: Told?, corrections: List<RecordRow>, sent: Int): RecordSummary {
        val row = record.row
        val waiting = progress[row.id]
        val needsPerson = waiting?.state == RecordProgress.State.ATTENTION
        val state = when (row.state) {
            RecordState.DRAFT -> RecordSummary.State.DRAFT
            RecordState.SENT -> RecordSummary.State.SENT
            RecordState.FINAL -> if (needsPerson) RecordSummary.State.ATTENTION else RecordSummary.State.WAITING
        }
        val review = told?.item?.takeIf { told.about }
        val finished = state == RecordSummary.State.WAITING || state == RecordSummary.State.SENT
        val elsewhere = told?.elsewhere == true
        val gone = row.gone && told == null
        val mayCorrect = finished && !elsewhere && !gone && isAllowed(row, review, sent)
        return RecordSummary(
            id = row.id,
            state = state,
            title = record.head?.title.orEmpty(),
            damaged = record.head == null,
            form = row.form,
            version = row.version,
            instance = row.instance,
            replaces = record.replaces,
            createdAt = row.createdAt,
            updatedAt = row.updatedAt,
            finalAt = row.finalAt,
            sentAt = row.sentAt,
            reason = waiting?.reason.orEmpty().ifEmpty { row.reason },
            sent = waiting?.sent ?: 0,
            size = waiting?.size ?: 0,
            review = review?.state.orEmpty(),
            note = review?.note.orEmpty(),
            lists = told?.item?.lists.orEmpty(),
            correctedBy = corrections.lastOrNull()?.id.orEmpty(),
            elsewhere = elsewhere,
            gone = gone,
            mode = row.mode,
            mayCorrect = mayCorrect && !isCorrected(corrections, review)
        )
    }

    /** One that the server put aside changed nothing, so the office may ask for another. */
    private fun isCorrected(corrections: List<RecordRow>, review: SubmissionItem?) =
        corrections.any { it.status != "quarantined" || review?.mayEdit != true }

    /**
     * The rules by which the server takes a correction or puts it aside. What it has more than the [sent] ones of
     * this phone is somebody else's, and nobody should correct what they cannot see.
     */
    private fun isAllowed(row: RecordRow, review: SubmissionItem?, sent: Int): Boolean {
        val form = forms[row.form]
        val editor = form != null && form.project in editor
        if (review == null) return editor || form?.settings?.allowEditSent == true
        return review.mayEdit || (editor && review.revision <= sent)
    }
}

private val KnownRecord.replaces: String get() = head?.replaces.orEmpty()

/** True for a project in which the person may correct any record. */
private val ProjectItem.mayEdit: Boolean get() = "submission.edit" in capabilities
