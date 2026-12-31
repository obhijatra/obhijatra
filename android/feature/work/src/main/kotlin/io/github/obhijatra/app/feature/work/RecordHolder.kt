// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import io.github.obhijatra.app.sync.device.SyncState
import io.github.obhijatra.app.sync.device.sync.FormChoice as Choice
import io.github.obhijatra.app.sync.device.vault.RecordSummary
import io.github.obhijatra.app.sync.device.vault.Topic
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.flow

/** One finished [record]. Its answers are read by the pages that show them. */
internal class RecordHolder(private val desk: Desk, scope: CoroutineScope, private val record: String) : WorkHolder {
    private val problem = MutableStateFlow<String?>(null)

    private val details = desk.live(scope, Topic.RECORDS, Topic.OUTBOX, Topic.FORMS) {
        Details(desk.vault.files.list(record).size, desk.engine.formChoices(record))
    }

    private val page: StateFlow<Loaded<RecordPage>> = desk.state(
        scope,
        Loaded.Soon,
        desk.records.shown,
        desk.forms.shown,
        details.shown,
        desk.engine.state
    ) { records, forms, details, sync ->
        records.then { r ->
            val mine = r.byId[record]?.takeIf { !it.isDraft }
            if (mine == null) Loaded.Failed(NOT_FOUND) else both(forms, details) { f, d -> pageOf(mine, r, f, d, sync) }
        }
    }

    private val seen: StateFlow<Seen> = desk.state(
        scope,
        Seen(),
        Seen(page.value),
        flow {
            var last = lastSeen()
            page.collect {
                last = Seen(it, last)
                emit(last)
            }
        }
    )

    private fun lastSeen() = seen.value

    val state: StateFlow<RecordScreenState> =
        desk.state(scope, RecordScreenState(), desk.sending, seen, desk.errands.running, problem) {
                sending,
                seen,
                running,
                problem
            ->
            RecordScreenState(sending, seen.page, busy = errand in running, problem, handedIn = seen.handedIn())
        }

    val actions = RecordActions(
        go = { desk.host.go(it) },
        back = desk.host::back,
        sendAgain = { send { desk.engine.retry(record) } },
        sendAs = { form -> send { desk.engine.sendAs(record, form) } },
        retry = {
            desk.records.again()
            desk.forms.again()
            details.again()
        }
    )

    private val errand get() = "send $record"

    /** Gets the record ready again and sends it. How that goes is on the screen anyway. */
    private fun send(prepare: suspend () -> Unit) = desk.errands.run(errand, { problem.value = it.code }) {
        problem.value = null
        prepare()
        desk.engine.sendNow()
    }
}

/** @property last what the record was when it was here for the last time. */
private data class Seen(val page: Loaded<RecordPage> = Loaded.Soon, val last: RecordItem? = page.orNull()?.record) {
    constructor(page: Loaded<RecordPage>, before: Seen) : this(page, page.orNull()?.record ?: before.last)

    /** A finished record leaves this phone only once the server has it, so one that was here a moment ago was sent. */
    fun handedIn(): RecordItem? = last.takeIf { (page as? Loaded.Failed)?.code == NOT_FOUND }
}

/** What only this screen needs. */
private class Details(val files: Int, val choices: List<Choice>)

private fun pageOf(mine: RecordSummary, all: RecordsHere, forms: FormsHere, more: Details, sync: SyncState) =
    RecordPage(
        record = mine.shown(forms.nameOf(mine.form), sync.progress[mine.id], all.isCorrected(mine)),
        form = mine.form,
        files = more.files,
        note = mine.note,
        isCorrection = mine.replaces.isNotEmpty(),
        corrects = all.all.find { it.instance == mine.replaces }?.id,
        correction = all.byId[mine.correctedBy]?.let { CorrectionOf(it.id, finished = !it.isDraft) },
        mayCorrect = mine.mayCorrect,
        // How the record was sealed stays true whatever becomes of its form.
        endToEnd = mine.mode == E2EE,
        hasKeysToSee = mine.mode == E2EE && forms.all.any { it.id == mine.form && it.endToEnd },
        listsWaiting = mine.lists == "waiting",
        elsewhere = mine.elsewhere,
        gone = mine.gone,
        choices = more.choices.map { FormChoice(it.form, it.name, it.version, it.projectName) }
    )
