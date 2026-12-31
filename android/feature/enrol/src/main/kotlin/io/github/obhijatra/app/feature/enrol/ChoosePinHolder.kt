// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.Enrolment
import io.github.obhijatra.app.sync.device.Session
import io.github.obhijatra.app.sync.device.sync.Policy
import io.github.obhijatra.app.sync.device.vault.pinProblem
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/**
 * Fills [ChoosePinScreen]: the end of joining, for the place that was just given or for one that has been waiting
 * since the app was closed.
 *
 * @param app the scope of the app, in which the store is made: it must not stay half made.
 */
class ChoosePinHolder(
    private val session: Session,
    private val joining: Joining,
    private val scope: CoroutineScope,
    private val app: CoroutineScope,
    private val host: EnrolHost
) : ChoosePinActions {
    private val mine: Enrolment? = joining.enrolment ?: session.now.value.unfinished

    private val shown = MutableStateFlow(
        ChoosePinState(
            step = stepOf(2, session.now.value),
            name = mine?.person.orEmpty(),
            // The rules of the organisation arrive with the first exchange; until then these hold.
            least = Policy().pinMin
        )
    )
    val state: StateFlow<ChoosePinState> = shown.asStateFlow()

    /** What was entered the first time, and what is being entered now. The screen hears only how many digits. */
    private var first = ""
    private var typed = ""

    init {
        // Somebody has given up this place, or finished it.
        if (mine == null) scope.launch { host.leave() }
    }

    override fun begin() = turnTo(PinStage.NEW)

    override fun back() = turnTo(PinStage.WHY)

    override fun startOver() = turnTo(PinStage.NEW)

    private fun turnTo(stage: PinStage) {
        if (shown.value.busy) return
        first = ""
        typed = ""
        shown.update { it.copy(stage = stage, entered = 0, fault = null, problem = null) }
    }

    override fun digit(digit: Int) = type { if (it.length < MOST_DIGITS) it + digit else it }

    override fun erase() = type { it.dropLast(1) }

    private fun type(change: (String) -> String) {
        if (shown.value.busy || shown.value.stage == PinStage.WHY) return
        typed = change(typed)
        shown.update { it.copy(entered = typed.length, fault = null, problem = null) }
    }

    override fun enter() {
        val now = shown.value
        if (now.busy) return
        when (now.stage) {
            PinStage.WHY -> Unit
            PinStage.NEW -> firstTime(now.least)
            PinStage.AGAIN -> if (typed == first) save(typed) else wrong(PinFault.NOT_THE_SAME)
        }
    }

    private fun firstTime(least: Int) {
        when (pinProblem(typed, least)) {
            null -> {
                first = typed
                typed = ""
                shown.update { it.copy(stage = PinStage.AGAIN, entered = 0, fault = null, problem = null) }
            }

            Code.PIN_TOO_SHORT -> wrong(PinFault.TOO_SHORT)

            else -> wrong(PinFault.TOO_SIMPLE)
        }
    }

    private fun wrong(fault: PinFault) {
        typed = ""
        shown.update { it.copy(entered = 0, fault = fault) }
    }

    private fun save(pin: String) {
        val place = mine ?: return
        shown.update { it.copy(busy = true, fault = null, problem = null) }
        joining.steps = shown.value.step.of
        scope.launch {
            var hasEarlier = false
            val problem = app.toItsEnd {
                val engine = session.device.createVault(place.id, pin)
                session.work(engine)
                // Their old store may still be on this phone. If that cannot be told now, "More" has it later.
                problemOf { hasEarlier = session.device.earlier(engine.vault.person).isNotEmpty() }
            }
            first = if (problem == null) "" else first
            typed = ""
            if (problem == null) {
                joining.forget()
                host.joined(if (hasEarlier) EnrolDestination.Earlier else EnrolDestination.FirstForms)
            } else if (isStillOpen(place)) {
                shown.update { it.copy(busy = false, entered = 0, problem = problem.code.key) }
            } else {
                // The store was made, and only opening it failed. Its lock takes the new PIN from now on.
                problemOf {
                    session.device.shown()
                    session.read()
                }
                joining.forget()
                host.leave()
            }
        }
    }

    /** False once the place has a PIN. If nobody can tell, the person may at least try again. */
    private suspend fun isStillOpen(place: Enrolment): Boolean {
        var open = true
        problemOf { open = session.device.unfinished().any { it.id == place.id } }
        return open
    }

    override fun stopJoining() {
        val place = mine ?: return
        if (shown.value.busy) return
        shown.update { it.copy(busy = true, problem = null) }
        scope.launch {
            val problem = app.toItsEnd {
                session.device.cancelEnrolment(place.id)
                session.read()
            }
            if (problem == null) {
                joining.forget()
                host.leave()
            } else {
                shown.update { it.copy(busy = false, problem = problem.code.key) }
            }
        }
    }
}
