// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import io.github.obhijatra.app.sync.device.Earlier
import io.github.obhijatra.app.sync.device.Person
import io.github.obhijatra.app.sync.device.SyncState
import io.github.obhijatra.app.sync.device.vault.RecordSummary
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.StateFlow

/** The first screen: what the person should know, what the office asks to correct, what was begun, and the forms. */
internal class FormsHolder(private val desk: Desk, scope: CoroutineScope) : MainHolder {
    override val frame = desk.frame

    private val page: StateFlow<Loaded<FormsPage>> =
        desk.state(scope, Loaded.Soon, desk.forms.shown, desk.records.shown) { f, r -> both(f, r, ::pageOf) }

    private val warnings: StateFlow<Warnings> = desk.state(
        scope,
        Warnings(),
        desk.engine.state,
        desk.rules.shown,
        desk.room,
        desk.earlier,
        desk.session.device.people,
        ::warningsOf
    )

    val state: StateFlow<FormsState> =
        desk.state(scope, FormsState(""), desk.session.now, warnings, page) { now, warnings, page ->
            FormsState(now.person?.name.orEmpty(), warnings.about(page.orNull()?.forms.orEmpty()), page)
        }

    fun retry() {
        desk.forms.again()
        desk.records.again()
    }
}

private fun pageOf(forms: FormsHere, records: RecordsHere) = FormsPage(
    told = forms.told,
    forms = forms.all,
    projects = forms.projects,
    drafts = records.draftsOf(forms),
    corrections = records.toCorrect.map { CorrectionItem(it.id, it.name, forms.nameOf(it.form), it.note) }
)

private fun warningsOf(
    sync: SyncState,
    rules: Loaded<Rules>,
    room: Room?,
    earlier: List<Earlier>,
    people: List<Person>
): Warnings {
    val known = rules.orNull()
    return Warnings(
        refused = sync.refused,
        clockWrong = sync.clockSkewMs != null,
        appTooOld = sync.updateNeeded,
        mostDaysOffline = known?.policy?.maxOfflineDays ?: 0,
        leastDigits = known?.policy?.pinMin?.takeIf { known.pinTooShort },
        freeBytes = room?.free,
        earlier = earlier.any { !it.agreed },
        leftover = people.any { it.leftover }
    )
}

/** Says that the server names other keys for one of the [forms]. That it wants to read along itself weighs more. */
private fun Warnings.about(forms: List<FormItem>): Warnings {
    val opened = forms.find { it.keys == KeyQuestion.OPENED }
    return copy(keysChanged = (opened ?: forms.find { it.keys == KeyQuestion.KEYS })?.id, mayRead = opened != null)
}

internal val RecordSummary.isDraft: Boolean get() = state == RecordSummary.State.DRAFT

/** What was begun, with the newest first. */
internal fun RecordsHere.draftsOf(forms: FormsHere): List<DraftItem> = drafts.map {
    DraftItem(it.id, it.name, forms.nameOf(it.form), it.updatedAt, correction = it.replaces.isNotEmpty())
}
