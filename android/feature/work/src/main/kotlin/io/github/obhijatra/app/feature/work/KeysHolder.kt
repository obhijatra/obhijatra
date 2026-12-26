// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.vault.FormSummary
import io.github.obhijatra.app.sync.device.vault.KeyQuestion as Asked
import io.github.obhijatra.app.sync.device.vault.Topic
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.isActive

/** Who can read the records of a [form]. */
internal class KeysHolder(private val desk: Desk, private val scope: CoroutineScope, private val form: String) :
    WorkHolder {
    private val problem = MutableStateFlow<String?>(null)

    private val here = desk.live(scope, Topic.FORMS) {
        desk.vault.library.form(form) ?: throw DeviceError(DeviceError.Code.NOT_FOUND)
    }

    val state: StateFlow<KeysState> =
        desk.state(scope, KeysState(), here.shown, desk.errands.running, problem) { here, running, problem ->
            KeysState(here.map { it.shown() }, busy = errand in running, problem)
        }

    val actions = KeysActions(desk.host::back, ::accept, here::again)

    private val errand get() = "accept $form"

    /** Accepts exactly what was on the screen: if the server has named other keys meanwhile, the store refuses it. */
    private fun accept() {
        val shown = here.shown.value.orNull() ?: return
        val change = shown.sealingChange ?: return
        desk.errands.run(errand, ::failed) {
            problem.value = null
            desk.vault.library.acceptSealing(form, change)
            if (!scope.isActive) return@run
            // With the first keys, the person was on their way to a new record.
            val first = shown.question == Asked.FIRST
            desk.host.go(if (first) WorkPlace.NewRecord(form) else WorkPlace.Main.FORMS, instead = true)
        }
    }

    private fun failed(e: Exception) {
        problem.value = e.code
        here.again()
    }
}

private fun FormSummary.shown() = KeysPage(
    form = FormName(item.name, item.titles),
    question = KeyQuestion.of(question.name.lowercase()),
    // As long as nobody has accepted any, these are the ones that the server names.
    accepted = if (question == Asked.FIRST) emptyList() else sealing.keys,
    asked = sealingChange?.keys.orEmpty(),
    canAccept = sealingChange != null
)
