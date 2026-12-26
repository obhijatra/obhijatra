// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.sync.device.sync.SubmissionItem

/** What a list of records shows. */
data class RecordSummary(
    val id: String,
    val state: State,
    val title: String,
    val form: String,
    val version: String,
    val instance: String,
    /** The instance that this record corrects, or "". */
    val replaces: String,
    val createdAt: Long,
    val updatedAt: Long,
    val finalAt: Long,
    val sentAt: Long,
    /** Why it needs attention, waits longer, or was put aside by the server; "" if nothing is wrong. */
    val reason: String,
    /** Bytes the server has, and bytes in all; both 0 for drafts. */
    val sent: Long,
    val size: Long,
    /** What the office decided: received, has_issues, approved or rejected; "" while it is not known. */
    val review: String,
    /** What to correct, while [review] is has_issues. */
    val note: String,
    /** "waiting" while its changes of shared lists have not been dealt with; "" while it is not known. */
    val lists: String,
    /** The newest record on this phone that corrects this one, finished or not; "" if there is none. */
    val correctedBy: String,
    /** The person has sent a newer revision of it from another device. */
    val elsewhere: Boolean,
    /** The server does not have it any more: it was deleted, or lost with a backup. */
    val gone: Boolean,
    /** True if the person may begin a correction now. */
    val mayCorrect: Boolean
) {
    enum class State {
        /** Being filled in. */
        DRAFT,

        /** Finished, sealed, and waiting to be sent. */
        WAITING,

        /** The server refused it for good ([reason] says why); a person must decide. */
        ATTENTION,

        /** The server has it, with every file. */
        SENT
    }
}

/** What the server says about a record on this phone. */
internal class Told(
    val item: SubmissionItem,
    /** This is the revision that the item is about, or the newest here if that one is not here. */
    val about: Boolean,
    /** The revision that the item is about came from another device. */
    val elsewhere: Boolean
)

/**
 * Finds the item of each record. It names one revision, and it tells about all of them: revisions that corrected
 * each other here are one record on the server.
 */
internal fun tell(rows: List<RecordRow>, items: List<SubmissionItem>): Map<String, Told> {
    val byInstance = items.associateBy { it.instance }
    val byId = items.associateBy { it.id }

    fun itemOf(row: RecordRow) = byInstance[row.instance] ?: byId[row.item]
    val told = HashMap<String, Told>()
    for (group in rows.groupBy { it.group }.values) {
        val ofGroup = group.firstNotNullOfOrNull(::itemOf)
        val newest = group.filter { it.state == RecordState.SENT }.maxByOrNull { it.finalAt }
        for (row in group) {
            val item = itemOf(row) ?: ofGroup ?: continue
            val elsewhere = group.none { it.instance == item.instance }
            val about = item.instance == row.instance || (elsewhere && row === newest)
            told[row.id] = Told(item, about, elsewhere && about)
        }
    }
    return told
}

/** Compares versions such as 0.10.2, number by number. */
internal fun isOlder(version: String, least: String): Boolean {
    val (a, b) = listOf(version, least).map { v -> numbers.findAll(v).map { it.value.toBigInteger() }.toList() }
    for ((i, n) in b.withIndex()) {
        val order = (a.getOrNull(i) ?: 0.toBigInteger()).compareTo(n)
        if (order != 0) return order < 0
    }
    return false
}

private val numbers = Regex("[0-9]+")
