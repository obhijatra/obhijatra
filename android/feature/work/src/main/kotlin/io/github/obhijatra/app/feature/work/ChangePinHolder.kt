// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import android.content.Context
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.deviceCode
import io.github.obhijatra.app.sync.device.sync.Policy
import io.github.obhijatra.app.sync.device.vault.pinProblem
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.isActive

internal class ChangePinHolder(private val desk: Desk, private val scope: CoroutineScope) : WorkHolder {
    /** What is wrong now, and how often something was. */
    private val refused = MutableStateFlow<Pair<PinFault?, Int>>(null to 0)

    val state: StateFlow<ChangePinState> = desk.state(
        scope,
        ChangePinState(),
        desk.rules.shown,
        desk.errands.running,
        refused
    ) { rules, running, (fault, times) -> ChangePinState(rules.least, busy = ERRAND in running, fault, times) }

    val actions = ChangePinActions(desk.host::back, ::change)

    private fun change(old: String, new: String, again: String) = desk.errands.run(ERRAND, { refuse(it.fault()) }) {
        faultIn(old, new, again)?.let { return@run refuse(it) }
        refused.update { (_, times) -> null to times }
        // Goes on to its end when the person leaves: nobody may be left in doubt about which PIN counts.
        desk.vault.changePin(old, new)
        desk.host.say(Context::pinChanged)
        if (scope.isActive) desk.host.back()
    }

    private fun refuse(fault: PinFault) = refused.update { (_, times) -> fault to times + 1 }

    private fun faultIn(old: String, new: String, again: String): PinFault? = when {
        old.isEmpty() -> PinFault.OldMissing

        else -> pinProblem(new, desk.rules.shown.value.least)?.fault() ?: when {
            new == old -> PinFault.SameAsOld
            again != new -> PinFault.NotTheSame
            else -> null
        }
    }

    private companion object {
        const val ERRAND = "change PIN"
    }
}

/** How many digits the organisation asks for. */
private val Loaded<Rules>.least: Int get() = (orNull()?.policy ?: Policy()).pinMin

private fun Exception.fault(): PinFault =
    if (this is DeviceError && code == Code.WRONG_PIN) PinFault.OldWrong(facts.triesLeft ?: 0) else deviceCode.fault()

private fun Code.fault(): PinFault = when (this) {
    Code.PIN_TOO_SHORT -> PinFault.TooShort
    Code.PIN_TOO_SIMPLE -> PinFault.TooSimple
    else -> PinFault.Other(key)
}

/** What to say in a snackbar when the PIN is another one. */
internal fun Context.pinChanged(): String = words(R.string.collect_pin_changed)
