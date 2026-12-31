// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import io.github.obhijatra.app.core.strings.errorWords
import io.github.obhijatra.app.sync.device.vault.RecordSummary
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow

/** Takes one person and everything of theirs off this phone. */
internal class LeaveHolder(private val desk: Desk, scope: CoroutineScope) : WorkHolder {
    private val problem = MutableStateFlow<String?>(null)

    val state: StateFlow<LeaveState> = desk.state(
        scope,
        LeaveState("", "", null, null),
        desk.session.now,
        desk.records.shown,
        desk.engine.state,
        desk.errands.running,
        problem
    ) { now, records, sync, running, problem ->
        val all = records.orNull()?.all
        LeaveState(
            person = now.person?.name.orEmpty(),
            site = now.person?.siteName.orEmpty(),
            drafts = all?.count { it.isDraft },
            sent = all?.count { it.state == RecordSummary.State.SENT },
            unsent = sync.unsent,
            attention = sync.attention,
            sending = FrameHolder.SENDING in running,
            leaving = ERRAND in running,
            problem = problem ?: (records as? Loaded.Failed)?.code
        )
    }

    val actions = LeaveActions(desk.host::back, ::send, { desk.host.go(WorkPlace.Main.OUTBOX) }, ::leave)

    private fun send() {
        problem.value = null
        desk.frame.sendNow { problem.value = it }
    }

    private fun leave() {
        val name = desk.name
        desk.errands.run(ERRAND, ::failed) {
            problem.value = null
            desk.session.remove(desk.vault.person)
            // Where to go now is in Session.now: somebody else's PIN, or joining a server.
            desk.host.say { personRemoved(name) }
        }
    }

    private fun failed(e: Exception) {
        problem.value = e.code
        // The store may be closed by now, and this screen with it.
        if (!desk.vault.unlocked.value) desk.host.say { errorWords(e.code) }
    }

    private companion object {
        const val ERRAND = "leave"
    }
}
