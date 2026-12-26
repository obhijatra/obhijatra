// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import android.content.Context
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow

/** What was begun and not finished. */
internal class DraftsHolder(private val desk: Desk, scope: CoroutineScope) : MainHolder {
    override val frame = desk.frame
    private val problem = MutableStateFlow<String?>(null)

    val state: StateFlow<DraftsState> =
        desk.state(scope, DraftsState(), desk.records.shown, desk.forms.shown, problem) { records, forms, problem ->
            DraftsState(both(records, forms) { r, f -> r.draftsOf(f) }, problem)
        }

    val actions = DraftsActions(::delete) {
        desk.records.again()
        desk.forms.again()
    }

    private fun delete(draft: String) = desk.errands.run("delete $draft", { problem.value = it.code }) {
        problem.value = null
        desk.vault.records.discard(draft)
        // On a locked screen it would only puzzle.
        if (desk.vault.unlocked.value) desk.host.say(Context::draftDeleted)
    }
}
