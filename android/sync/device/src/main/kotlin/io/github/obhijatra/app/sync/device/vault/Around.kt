// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.sync.device.sync.FormItem
import io.github.obhijatra.app.sync.device.sync.ProjectItem
import io.github.obhijatra.app.sync.device.sync.SubmissionItem

/** What has to be known besides a record itself to say how it stands. */
internal class Around(
    val records: List<Pair<RecordRow, Head>>,
    submissions: List<SubmissionItem>,
    forms: List<FormItem>,
    projects: List<ProjectItem>
) {
    /** By the instance that is corrected: the records that do it, oldest first. */
    private val corrections = records.filter { (_, head) -> head.replaces.isNotEmpty() }
        .sortedBy { (row) -> row.createdAt }
        .groupBy({ (_, head) -> head.replaces }, { (row) -> row })

    /** By record: what the server says about it. */
    private val told = tell(records.map { (row) -> row }, submissions)

    /** By the first of a row of corrections: how many of them the server has from this phone. */
    private val sent =
        records.filter { (row) -> row.state == RecordState.SENT }.groupingBy { (row) -> row.group }.eachCount()
    private val forms = forms.associateBy { it.id }

    /** Projects in which the person may correct any record. */
    private val editor = projects.filter { "submission.edit" in it.capabilities }.map { it.id }.toSet()

    fun summary(row: RecordRow, head: Head, waiting: PackageRow?): RecordSummary {
        val needsPerson = waiting?.state == PackageState.ATTENTION
        val state = when (row.state) {
            RecordState.DRAFT -> RecordSummary.State.DRAFT
            RecordState.SENT -> RecordSummary.State.SENT
            RecordState.FINAL -> if (needsPerson) RecordSummary.State.ATTENTION else RecordSummary.State.WAITING
        }
        val told = told[row.id]
        val review = told?.item?.takeIf { told.about }
        val corrections = corrections[row.instance].orEmpty()
        val finished = state == RecordSummary.State.WAITING || state == RecordSummary.State.SENT
        val elsewhere = told?.elsewhere == true
        val gone = row.gone && told == null
        return RecordSummary(
            id = row.id,
            state = state,
            title = head.title,
            form = row.form,
            version = row.version,
            instance = row.instance,
            replaces = head.replaces,
            createdAt = row.createdAt,
            updatedAt = row.updatedAt,
            finalAt = row.finalAt,
            sentAt = row.sentAt,
            reason = waiting?.reason.orEmpty().ifEmpty { row.reason },
            sent = waiting?.parts.orEmpty().sumOf { it.have },
            size = waiting?.parts.orEmpty().sumOf { it.size },
            review = review?.state.orEmpty(),
            note = review?.note.orEmpty(),
            lists = told?.item?.lists.orEmpty(),
            correctedBy = corrections.lastOrNull()?.id.orEmpty(),
            elsewhere = elsewhere,
            gone = gone,
            mayCorrect = finished && !elsewhere && !gone && isAllowed(row, review) && !isCorrected(corrections, review)
        )
    }

    /** One that the server put aside changed nothing, so the office may ask for another. */
    private fun isCorrected(corrections: List<RecordRow>, review: SubmissionItem?) =
        corrections.any { it.status != "quarantined" || review?.mayEdit != true }

    /**
     * The rules by which the server takes a correction or puts it aside. What it has more than this phone has sent
     * is somebody else's, and nobody should correct what they cannot see.
     */
    private fun isAllowed(row: RecordRow, review: SubmissionItem?): Boolean {
        val form = forms[row.form]
        val editor = form != null && form.project in editor
        if (review == null) return editor || form?.settings?.allowEditSent == true
        return review.mayEdit || (editor && review.revision <= (sent[row.group] ?: 0))
    }
}
