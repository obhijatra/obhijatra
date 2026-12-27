// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.foundation.text.input.clearText
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.Earlier
import io.github.obhijatra.app.sync.device.Session
import io.github.obhijatra.app.sync.device.SyncEngine
import io.github.obhijatra.app.sync.device.isCode
import io.github.obhijatra.app.sync.device.sync.ItemKind
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/**
 * Fills [EarlierScreen] for the person who is working with [engine].
 *
 * @param app the scope of the app, in which things are moved: they go on moving when the screen is left, until the
 * store is locked. What is left then is found here again.
 */
class EarlierHolder(
    private val session: Session,
    private val engine: SyncEngine,
    private val scope: CoroutineScope,
    private val app: CoroutineScope,
    private val host: EnrolHost
) : EarlierActions {
    private data class Told(
        /** Everything that is left, the newest first; null before the phone has looked. */
        val left: List<Earlier>? = null,
        /** The ID of the store that the person has just said is theirs. */
        val claimed: String = "",
        val forgotten: Boolean = false,
        val wrongPin: String? = null,
        val problem: String? = null,
        val busy: Boolean = false,
        val moved: Moved? = null
    ) {
        val old: Earlier? get() = left?.firstOrNull()
    }

    private val me = engine.vault.person
    private val pin = TextFieldState()
    private val told = MutableStateFlow(Told())
    val state: StateFlow<EarlierState> =
        told.map(::shown).stateIn(scope, SharingStarted.Eagerly, shown(told.value))

    init {
        scope.launch {
            val problem = look()
            if (problem != null) told.update { it.copy(problem = problem) }
        }
    }

    private fun shown(t: Told): EarlierState {
        val old = t.old
        val stage = when {
            old != null && !old.sameAccount && !old.agreed && t.claimed != old.id -> EarlierStage.WHO
            old != null && old.canOpen && !t.forgotten -> EarlierStage.PIN
            else -> EarlierStage.WITHOUT_PIN
        }
        val left = old?.run { LeftBehind(name, waiting, finishedFrom, finishedTo, drafts, canOpen, triesLeft) }
        return EarlierState(left, stage, pin, t.wrongPin, t.problem, t.busy, t.moved, looked = t.left != null)
    }

    /** Reads what is left. Gives the code of what went wrong; then what was known stays. */
    private suspend fun look(): String? {
        var left = emptyList<Earlier>()
        val problem = problemOf { left = session.device.earlier(me) }
        if (problem != null) return problem.toShow
        if (left.firstOrNull()?.id != told.value.old?.id) {
            pin.clearText()
            told.update { it.copy(forgotten = false, wrongPin = null) }
        }
        told.update { it.copy(left = left) }
        return null
    }

    override fun later() {
        if (!told.value.busy) scope.launch { goOn() }
    }

    override fun itIsMe() = told.update { if (it.busy) it else it.copy(claimed = it.old?.id.orEmpty()) }

    override fun itIsSomebodyElse() = work { session.device.notSame(it, me) }

    override fun forgotten() = told.update { if (it.busy) it else it.copy(forgotten = true) }

    override fun remembered() = told.update { if (it.busy) it else it.copy(forgotten = false) }

    override fun bring() {
        val typed = pin.text.toString()
        if (typed.isEmpty()) return
        work(R.string.collect_earlier_done) { old ->
            session.device.openEarlier(old, typed)
            session.device.bringOver(old, me) { done, whole ->
                told.update { it.copy(moved = Moved(done.toInt(), whole.toInt())) }
                // The person waits for this, so the store must not lock because nobody touches the screen.
                engine.used()
            }
        }
    }

    override fun bringFinished() = work { session.device.bringOver(it, me, withoutPin = true) }

    private fun work(done: Int? = null, what: suspend (old: String) -> Unit) {
        val old = told.value.old ?: return
        if (told.value.busy) return
        told.update { it.copy(busy = true, wrongPin = null, problem = null) }
        scope.launch {
            val problem = app.toItsEnd { what(old.id) }
            // Also after an error, because too many wrong PINs change what is possible.
            val unread = look()
            val aboutPin = problem?.isCode(Code.WRONG_PIN, Code.PIN_WAIT, Code.PIN_LOCKED) == true
            told.update {
                it.copy(
                    busy = false,
                    moved = null,
                    wrongPin = problem.toShow.takeIf { aboutPin },
                    problem = problem.toShow.takeIf { !aboutPin } ?: unread
                )
            }
            if (problem != null || unread != null) return@launch
            if (done != null) host.say(done)
            // What stays for want of the PIN is found under "More".
            if (told.value.left.orEmpty().all { it.agreed }) goOn()
        }
    }

    /** Whoever has just joined waits for their first forms; everybody else goes back to where they came from. */
    private suspend fun goOn() {
        var hasNews = true
        problemOf { hasNews = engine.vault.library.all(ItemKind.SITE).isNotEmpty() }
        if (hasNews) host.leave() else host.go(EnrolDestination.FirstForms)
    }
}
