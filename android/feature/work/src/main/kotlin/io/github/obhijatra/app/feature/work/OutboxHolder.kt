// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import io.github.obhijatra.app.sync.device.RecordProgress
import io.github.obhijatra.app.sync.device.SyncState
import io.github.obhijatra.app.sync.device.vault.RecordSummary
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.combine

/** Everything that is finished. There can be 10,000 of them, so sorting and searching are done here. */
internal class OutboxHolder(private val desk: Desk) : MainHolder {
    override val frame = desk.frame
    private val typed = MutableStateFlow("")

    /** What does not change with every piece that is sent. */
    private class Found(
        val sent: List<RecordItem>,
        val unsent: List<Unsent>,
        val all: Int,
        val unseen: Set<String>,
        val typed: String
    )

    private class Unsent(val record: RecordSummary, val form: FormName?, val corrected: Boolean)

    /** Not even its first value is made on the main thread. */
    private val found: StateFlow<Loaded<Found>> = desk.state(
        desk.scope,
        nothing = Loaded.Soon,
        first = Loaded.Soon,
        combine(desk.records.shown, desk.forms.shown, desk.host.looks, typed) { records, forms, looks, typed ->
            both(records, forms) { r, f -> find(r, f, typed, looks) }
        }
    )

    val state: StateFlow<Loaded<OutboxPage>> =
        desk.state(desk.scope, Loaded.Soon, found, desk.engine.state) { found, sync -> found.map { it.with(sync) } }

    private fun find(records: RecordsHere, forms: FormsHere, typed: String, looks: Looks): Found {
        val finished = records.all.filter { !it.isDraft }
        val wanted = if (typed.isEmpty()) {
            finished
        } else {
            finished.filter { matches(it.title, forms.nameOf(it.form), typed, looks.language.code) }
        }
        val (sent, unsent) = wanted.partition { it.state == RecordSummary.State.SENT }
        return Found(
            sent.map { it.shown(forms.nameOf(it.form), corrected = records.isCorrected(it)) }.at(Stage.SENT),
            unsent.map { Unsent(it, forms.nameOf(it.form), records.isCorrected(it)) },
            finished.size,
            records.unseen,
            typed
        )
    }

    private fun Found.with(sync: SyncState): OutboxPage {
        val unsent = unsent.map { it.record.shown(it.form, sync.progress[it.record.id], it.corrected) }
        return OutboxPage(
            attention = unsent.at(Stage.ATTENTION),
            waiting = unsent.at(Stage.WAITING),
            sent = sent,
            all = all,
            unseen = unseen.count { it in sync.progress },
            search = typed
        )
    }

    fun search(text: String) {
        typed.value = text.trim()
    }

    fun retry() {
        desk.records.again()
        desk.forms.again()
    }
}

/** What waits stands in the order in which it is sent, the rest with the newest first. */
internal fun List<RecordItem>.at(stage: Stage): List<RecordItem> = filter { it.stage == stage }.let { found ->
    when (stage) {
        Stage.WAITING -> found.sortedBy { it.finishedAt }
        Stage.ATTENTION -> found.sortedByDescending { it.finishedAt }
        Stage.SENT -> found.sortedByDescending { it.sentAt }
    }
}

/** A finished record as the screens show it. What is known about sending it is newer than the record itself. */
internal fun RecordSummary.shown(
    form: FormName?,
    progress: RecordProgress? = null,
    corrected: Boolean = false
): RecordItem = RecordItem(
    id = id,
    title = name,
    form = form,
    stage = when (state) {
        RecordSummary.State.ATTENTION -> Stage.ATTENTION
        RecordSummary.State.SENT -> Stage.SENT
        else -> Stage.WAITING
    },
    finishedAt = finalAt,
    sentAt = sentAt,
    reason = progress?.reason ?: reason,
    arrived = progress?.sent ?: sent,
    size = progress?.size ?: size,
    onTheWay = progress?.state == RecordProgress.State.SENDING,
    nextTry = progress?.nextAt ?: 0,
    byHand = progress?.byHand == true,
    hasLargeFile = progress?.hasLargeFile == true,
    review = Review.of(review),
    corrected = corrected
)
