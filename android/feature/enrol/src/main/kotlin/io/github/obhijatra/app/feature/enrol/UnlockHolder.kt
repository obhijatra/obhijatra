// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import io.github.obhijatra.app.core.designsystem.RecordState
import io.github.obhijatra.app.core.strings.Language
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.Now
import io.github.obhijatra.app.sync.device.Person
import io.github.obhijatra.app.sync.device.RecordProgress
import io.github.obhijatra.app.sync.device.Session
import io.github.obhijatra.app.sync.device.SyncState
import io.github.obhijatra.app.sync.device.stability.Connection
import kotlin.time.ComparableTimeMark
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.TimeSource
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.flow.transformLatest
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/**
 * Fills [UnlockScreen]. When the PIN was right nothing is said to the app: the lock goes because somebody is
 * [working][Now.working], and [whereTo] says who goes on where.
 *
 * @param app the scope of the app, in which the store is opened: a try counts, whatever becomes of the screen.
 * @param time for the wait after wrong PINs, which is counted only while somebody looks at the screen.
 */
@OptIn(ExperimentalCoroutinesApi::class)
class UnlockHolder(
    private val session: Session,
    private val scope: CoroutineScope,
    private val app: CoroutineScope,
    private val host: EnrolHost,
    private val time: TimeSource.WithComparableMarks = TimeSource.Monotonic
) : UnlockActions {
    /** What belongs to one person and to this screen. It begins anew when somebody else is chosen. */
    private data class Try(
        val person: String,
        val typed: String = "",
        val busy: Boolean = false,
        val triesLeft: Int? = null,
        /** When the next try is allowed; null for now. */
        val next: ComparableTimeMark? = null,
        val problem: String? = null,
        val pinLost: Boolean = false,
        val offlineTooLong: Boolean = false,
        val connecting: Boolean = false
    )

    private val own = MutableStateFlow(tryOf(session.now.value.person))
    private val sync = session.sync.stateIn(scope, SharingStarted.Eagerly, null)

    val state: StateFlow<UnlockState> = combine(session.now, sync, own, ::Triple)
        .transformLatest { (now, sync, own) ->
            val shown = shown(now, sync, own)
            secondsUntil(shown.next).collect { emit(shown.state.copy(waitMs = it * SECOND)) }
        }
        .stateIn(scope, SharingStarted.WhileSubscribed(), firstState())

    init {
        scope.launch {
            // Not each time something about people is read again: why the last PIN was wrong has to stay.
            session.now.map { it.person }.distinctUntilChanged { a, b -> a?.id == b?.id && a?.waitMs == b?.waitMs }
                .collect { person ->
                    own.update { old ->
                        val fresh = tryOf(person)
                        if (old.person == fresh.person) old.copy(next = fresh.next) else fresh
                    }
                }
        }
    }

    private fun tryOf(person: Person?) = Try(person?.id.orEmpty(), next = after(person?.waitMs))

    private fun after(waitMs: Long?): ComparableTimeMark? =
        waitMs?.takeIf { it > 0 }?.let { time.markNow() + it.milliseconds }

    // ---- What is shown ----

    private class Shown(val state: UnlockState, val next: ComparableTimeMark?)

    private fun firstState(): UnlockState {
        val shown = shown(session.now.value, null, own.value)
        return shown.state.copy(waitMs = secondsLeft(shown.next) * SECOND)
    }

    private fun shown(now: Now, sync: SyncState?, own: Try): Shown {
        val person = now.person
        // Of a person who was just changed only this is known.
        val mine = if (own.person == person?.id.orEmpty()) own else tryOf(person)
        val state = UnlockState(
            person = person?.let(::nameOf) ?: PersonName("", "", ""),
            people = now.people.map(::nameOf),
            entered = mine.typed.length,
            // Until the app has taken the lock away, its keys do not come back.
            busy = mine.busy || now.working != null,
            triesLeft = mine.triesLeft,
            triesFromBefore = person?.triesLeft?.takeIf { mine.triesLeft == null },
            problem = mine.problem,
            pinLost = mine.pinLost || person?.pinLocked == true,
            offlineTooLong = mine.offlineTooLong || sync?.offlineTooLong == true,
            connecting = mine.connecting,
            unsent = sync?.let(::unsentOf),
            drafts = sync?.drafts ?: 0,
            emptied = now.emptied
        )
        return Shown(state, mine.next)
    }

    private fun nameOf(person: Person) = PersonName(person.id, person.name, person.siteName, person.nameDamaged)

    private fun secondsLeft(next: ComparableTimeMark?): Long {
        val left = next?.let { -it.elapsedNow().inWholeMilliseconds } ?: 0
        return if (left <= 0) 0 else (left + SECOND - 1) / SECOND
    }

    private fun secondsUntil(next: ComparableTimeMark?): Flow<Long> = flow {
        var left = secondsLeft(next)
        emit(left)
        while (left > 0) {
            delay(SECOND)
            left = secondsLeft(next)
            emit(left)
        }
    }

    // ---- What the person does ----

    override fun digit(digit: Int) = type { if (it.length < MOST_DIGITS) it + digit else it }

    override fun erase() = type { it.dropLast(1) }

    private fun type(change: (String) -> String) =
        own.update { if (it.busy || secondsLeft(it.next) > 0) it else it.copy(typed = change(it.typed)) }

    override fun unlock() {
        val now = own.value
        if (now.busy || now.typed.isEmpty() || secondsLeft(now.next) > 0) return
        own.value = now.copy(busy = true, triesLeft = null, problem = null)
        scope.launch {
            val problem = app.toItsEnd { session.unlock(now.typed) }
            // The office may have emptied the phone meanwhile, and then somebody else is asked.
            own.update { if (it.person == now.person) it.after(problem) else it }
        }
    }

    private fun Try.after(problem: DeviceError?): Try {
        val next = copy(typed = "", busy = false)
        return when (problem?.code) {
            null -> next
            Code.WRONG_PIN -> next.copy(triesLeft = problem.facts.triesLeft, next = after(problem.facts.waitMs))
            Code.PIN_WAIT -> next.copy(next = after(problem.facts.waitMs))
            Code.PIN_LOCKED -> next.copy(pinLost = true)
            Code.OFFLINE_TOO_LONG -> next.copy(offlineTooLong = true)
            else -> next.copy(problem = problem.toShow)
        }
    }

    override fun choose(person: String) {
        // Whose PIN is being checked has to stay clear.
        if (!own.value.busy) scope.launch { session.choose(person) }
    }

    override fun join() = host.go(EnrolDestination.Join)

    /** News from the server open the store again. They come without the PIN. */
    override fun connect() {
        val now = own.value
        if (now.connecting || now.person.isEmpty()) return
        own.value = now.copy(connecting = true, problem = null)
        scope.launch {
            var sent: SyncState? = null
            val problem = problemOf { sent = session.device.engine(now.person).sendNow() }
            own.update {
                if (it.person != now.person) return@update it
                val stillTooLong = sent?.offlineTooLong ?: it.offlineTooLong
                it.copy(
                    connecting = false,
                    offlineTooLong = stillTooLong,
                    problem = problem.toShow ?: sent?.error?.key?.takeIf { stillTooLong }
                )
            }
        }
    }

    override fun language(language: Language) = host.choose(language)

    private companion object {
        const val SECOND = 1000L
    }
}

/** What waits to be sent, in the order of what matters most to the person. Null when nothing does. */
internal fun unsentOf(sync: SyncState): Unsent? {
    val waiting = sync.unsent - sync.attention
    val isSending = sync.activity == SyncState.Activity.SENDING &&
        sync.progress.values.any { it.state == RecordProgress.State.SENDING }
    return when {
        sync.attention > 0 -> Unsent(sync.attention, RecordState.ATTENTION)
        waiting <= 0 -> null
        isSending -> Unsent(waiting, RecordState.SENDING)
        sync.connection == Connection.OFFLINE -> Unsent(waiting, RecordState.OFFLINE)
        else -> Unsent(waiting, RecordState.WAITING)
    }
}
