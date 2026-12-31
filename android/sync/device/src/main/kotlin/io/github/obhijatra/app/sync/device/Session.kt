// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device

import java.util.concurrent.atomic.AtomicBoolean
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.flow.emitAll
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.transformLatest
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/** Remembers, outside every store, the ID of whoever worked last. It says nothing about the person. */
interface LastPerson {
    var id: String?
}

/** Who may use the app now. */
data class Now(
    /** False until everything on this phone was looked at. */
    val started: Boolean = false,
    /** Why the app cannot start; null if it can. [Session.start] may be called again. */
    val failure: DeviceError? = null,
    /** Those who can still open their store, each once: whoever joined again works in the newer one. */
    val people: List<Person> = emptyList(),
    /** Somebody whose code was accepted and who has not chosen a PIN yet. */
    val unfinished: Enrolment? = null,
    /** The person whose PIN is asked for, or who is working; null when nobody uses this phone. */
    val person: Person? = null,
    /** The engine of the person who is working, with their store open. Null while the app is locked. */
    val working: SyncEngine? = null,
    /** The office has emptied the store of whoever worked last. Nothing else would tell them why. */
    val emptied: Boolean = false
)

/**
 * Who uses this phone and who is working, for all screens together. One for the whole app. [Now.working] goes back to
 * null as soon as that person's store is locked, by whatever; nothing of theirs may be shown after that.
 */
class Session(val device: Device, private val scope: CoroutineScope, private val last: LastPerson) {
    private val state = MutableStateFlow(Now())
    val now: StateFlow<Now> = state.asStateFlow()

    /** How sending goes for the person who was chosen, also while the app is locked. */
    @OptIn(ExperimentalCoroutinesApi::class)
    val sync: Flow<SyncState?> = now.map { it.person?.id }.distinctUntilChanged().transformLatest { id ->
        emit(null)
        // Somebody who is removed at this moment has nothing to say any more.
        val engine = id?.let { engineOf(it) } ?: return@transformLatest
        emitAll(engine.state)
    }

    private val reading = Mutex()
    private val watching = AtomicBoolean()

    @Volatile
    private var untilLocked: Job? = null

    /** Opens what is stored here and starts sending. Nobody needs a PIN for that. Once more does no harm. */
    suspend fun start() {
        try {
            device.start()
            read()
            state.update { it.copy(started = true, failure = null) }
        } catch (e: DeviceError) {
            return state.update { it.copy(failure = e) }
        }
        if (watching.compareAndSet(false, true)) scope.launch { device.people.drop(1).collect { readQuietly() } }
    }

    private suspend fun readQuietly() = try {
        read()
    } catch (_: DeviceError) {
        // What is shown stays until the next change.
    }

    /** Reads again who uses this phone, for example after somebody has joined or given up joining. */
    suspend fun read() = reading.withLock {
        val everyone = device.people.value
        val people = everyone.filter { !it.leftover && it.newer.isEmpty() }
        val unfinished = device.unfinished().lastOrNull()
        val before = last.id
        state.update { old ->
            val chosen = people.find { it.id == old.person?.id }
            val next = chosen ?: people.find { it.id == before } ?: people.firstOrNull()
            old.copy(
                people = people,
                unfinished = unfinished,
                person = next,
                working = old.working?.takeIf { it.vault.unlocked.value && next?.id == it.vault.person },
                emptied = if (chosen != null) old.emptied else before != null && next?.id != before
            )
        }
    }

    /** Asks for the PIN of this person from now on. Whoever is working is locked out first. */
    suspend fun choose(person: String) {
        if (state.value.person?.id == person) return
        lock()
        state.update { old -> old.copy(person = old.people.find { it.id == person } ?: old.person) }
    }

    /** Opens the store of the person who was chosen. Throws a [DeviceError], for example WRONG_PIN. */
    suspend fun unlock(pin: String) {
        val person = state.value.person ?: throw DeviceError(DeviceError.Code.NOT_FOUND)
        val engine = device.engine(person.id)
        engine.vault.unlock(pin)
        work(engine)
    }

    /** From now on the screens are this person's, until their store is locked. Anybody else is locked out first. */
    suspend fun work(engine: SyncEngine) {
        val person = engine.vault.person
        state.value.working?.takeIf { it !== engine }?.vault?.lock()
        // Somebody who has just joined comes into the list one step later.
        device.people.first { all -> all.any { it.id == person } }
        last.id = person
        read()
        untilLocked?.cancel()
        state.update { old ->
            old.copy(person = old.people.find { it.id == person }, working = engine, emptied = false)
        }
        untilLocked = scope.launch(start = CoroutineStart.UNDISPATCHED) {
            engine.vault.unlocked.first { !it }
            state.update { if (it.working === engine) it.copy(working = null) else it }
        }
    }

    /** Takes a person and everything of theirs off this phone. Throws UNSENT_RECORDS. */
    suspend fun remove(person: String) {
        device.remove(person)
        if (last.id == person) last.id = null
        read()
    }

    /** Locks. A form that is open saves first. */
    suspend fun lock() {
        state.value.working?.vault?.lock()
        state.update { it.copy(working = null) }
    }

    private suspend fun engineOf(person: String): SyncEngine? = try {
        device.engine(person)
    } catch (_: DeviceError) {
        null
    }
}
