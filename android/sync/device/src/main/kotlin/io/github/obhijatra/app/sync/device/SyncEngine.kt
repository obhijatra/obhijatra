// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device

import io.github.obhijatra.app.sync.device.stability.Monitor
import io.github.obhijatra.app.sync.device.sync.Client
import io.github.obhijatra.app.sync.device.sync.ClientInfo
import io.github.obhijatra.app.sync.device.sync.FormChoice
import io.github.obhijatra.app.sync.device.sync.Order
import io.github.obhijatra.app.sync.device.sync.PackOptions
import io.github.obhijatra.app.sync.device.sync.Plan
import io.github.obhijatra.app.sync.device.sync.StateKeeper
import io.github.obhijatra.app.sync.device.sync.Turns
import io.github.obhijatra.app.sync.device.sync.Wish
import io.github.obhijatra.app.sync.device.sync.finalise
import io.github.obhijatra.app.sync.device.sync.formChoices
import io.github.obhijatra.app.sync.device.sync.isHome
import io.github.obhijatra.app.sync.device.sync.packAgain
import io.github.obhijatra.app.sync.device.sync.sendAs
import io.github.obhijatra.app.sync.device.vault.Answers
import io.github.obhijatra.app.sync.device.vault.AutoLock
import io.github.obhijatra.app.sync.device.vault.PersonRow
import io.github.obhijatra.app.sync.device.vault.Topic
import io.github.obhijatra.app.sync.device.vault.Vault
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.async
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.job
import kotlinx.coroutines.launch
import kotlinx.coroutines.plus
import kotlinx.coroutines.withTimeoutOrNull

private const val DAY = 24 * 3_600_000L

/** In the background it is worth staying awake for the next piece of a large file if it may go this soon. */
private const val STAY_FOR_MS = 30_000L

/**
 * Keeps one person's data in step with the server: sends, receives, and says how it is going. It goes on working
 * while the store is locked, with what is sealed already.
 */
class SyncEngine internal constructor(
    val vault: Vault,
    person: PersonRow,
    scope: CoroutineScope,
    work: CoroutineDispatcher,
    private val about: () -> ClientInfo,
    /** Called when nothing is left of a store that was only an outbox, so that the last traces can be removed. */
    private val isOver: () -> Unit
) {
    /** What this engine remembers between two steps needs no locks, because all of it runs one after the other. */
    private val own = scope + SupervisorJob(scope.coroutineContext.job) + work.limitedParallelism(1)

    private val phone = vault.phone
    private val keeper = StateKeeper(vault)
    internal val monitor: Monitor = Monitor(phone.network, phone::elapsed) { vault.personRow().isHome(client.hello()) }
    private val client: Client =
        Client(phone, person.url, person.site, person.requestKey, monitor) { vault.personRow().office.forRequests() }
    private val turns = Turns(vault, client, monitor, keeper, about)
    private val autoLock = AutoLock(vault)
    private val wake = Channel<Unit>(Channel.CONFLATED)

    @Volatile
    private var running: Job? = null

    /** Everything that screens show about sending and receiving. */
    val state: StateFlow<SyncState> = keeper.state

    // ---- For screens ----

    /**
     * Sends and receives now, whatever the connection looks like and without waiting for the time of the next try.
     * Returns when done; the state then says how it went. It goes on if the caller is cancelled.
     */
    suspend fun sendNow(overMobileData: Boolean = false): SyncState {
        own.launch {
            turns.take(Wish(overMobileData))
            wake.trySend(Unit)
        }.join()
        return state.value
    }

    /**
     * The person has let the app into the network in which the server is; Android tells nobody of that. Goes on as on
     * another network: what waits for "Send now" goes on waiting for it.
     */
    fun networkOpened() {
        own.launch {
            turns.moved()
            turns.news.ask(urgent = true)
            wake.trySend(Unit)
        }
    }

    /**
     * Finishes a draft: seals and signs it and puts it in the outbox. A draft says more than a finished record, such
     * as answers to questions that do not apply now: [answers] are the finished ones, and take the place of those of
     * the draft in the moment in which it is finished. Whatever breaks this off before leaves the draft as it was.
     * [files] names those that the answers refer to; without it every file of the record goes along. [onProgress]
     * hears of the bytes sealed so far and in all.
     */
    suspend fun finalise(
        record: String,
        files: Collection<String>? = null,
        answers: Answers? = null,
        onProgress: (done: Long, total: Long) -> Unit = { _, _ -> }
    ) = finalise(vault, record, PackOptions(about(), files, answers, onProgress))

    /**
     * Tries a record again that needs attention. It is sealed and signed afresh from the copy on this phone, so this
     * needs the open store.
     */
    suspend fun retry(record: String) = packAgain(vault, record, PackOptions(about()))

    /**
     * For a record with the reason "unknown_form": forms that the server has under the same name and version, each
     * with its project. The same project comes back by itself; for another one the person chooses. Needs the open
     * store.
     */
    suspend fun formChoices(record: String): List<FormChoice> = formChoices(vault, record)

    /** Sends a record as one of the forms that [formChoices] gave. Nothing is sealed again. */
    suspend fun sendAs(record: String, form: String) = sendAs(vault, record, form)

    /** The person has touched the screen, or is still there without it, for example during a recording. */
    fun used() = autoLock.used()

    // ---- For the device ----

    /** Works until [stop]: sends, receives, and locks the store after a time without use. */
    internal fun start() {
        if (running != null) return
        running = own.launch {
            turns.opened()
            // Undispatched, so that nothing which happens from now on is missed.
            launch(start = CoroutineStart.UNDISPATCHED) { vault.news.collect(::noticed) }
            launch(start = CoroutineStart.UNDISPATCHED) { phone.network.facts.drop(1).collect { networkChanged() } }
            launch { monitor.connection.collect { now -> keeper.set { it.copy(connection = now) } } }
            launch { autoLock.run() }
            launch { keeper.run() }
            keeper.read()
            loop()
        }
    }

    /** Ends everything that is running here. For good: after this another engine must be made. */
    internal suspend fun stop() = own.coroutineContext.job.cancelAndJoin()

    /** The app is on the screen again. */
    internal fun shown() {
        autoLock.cameBack()
        ask()
    }

    /** Asks for news at the next chance, for example because records came from another store. */
    internal fun askForNews() = ask(urgent = true)

    /** Asks whether the server still knows this device and what it orders, and sends nothing. See [Turns.ask]. */
    internal suspend fun askIfKnown(): List<Order> = here { turns.ask() }

    /** Carries out orders that [askIfKnown] has returned. */
    internal suspend fun obey(orders: List<Order>) = here { turns.obey(orders) }

    /** Ends with the coroutine that asked for it. */
    private suspend fun <T> here(work: suspend () -> T): T {
        val working = own.async { work() }
        return try {
            working.await()
        } finally {
            working.cancel()
        }
    }

    /**
     * Does what can be done now, without waiting for a better time. Safe while the engine is also running, because
     * both take their turns one after the other. Says what is left that does not need the person.
     */
    internal suspend fun runInBackground(): BackgroundResult {
        val work = own.async {
            // Nobody watched the network while the app was closed.
            monitor.giveAnotherChance()
            turns.moved()
            turns.news.ask()
            var plan = turns.take()
            while (plan.wait == 0L || (plan.trickling && plan.wait <= STAY_FOR_MS)) {
                delay(plan.wait)
                plan = turns.take()
            }
            if (plan.isOver) isOver()
            if (plan.isOver) BackgroundResult.DONE else whatIsLeft()
        }
        try {
            work.join()
        } finally {
            work.cancel()
        }
        // An engine that was stopped meanwhile, because the person was removed, has nothing left to do.
        return if (work.isCancelled) BackgroundResult.DONE else work.await()
    }

    private suspend fun whatIsLeft(): BackgroundResult = try {
        turns.whatIsLeft()
    } catch (_: DeviceError) {
        // The disk may do better next time.
        BackgroundResult.LATER
    }

    // ---- When ----

    private suspend fun loop() {
        while (true) {
            val plan = turns.take()
            if (plan.isOver) return isOver()
            currentCoroutineContext().ensureActive()
            // Whatever matters wakes the loop before that.
            withTimeoutOrNull(minOf(plan.wait, DAY)) { wake.receive() }
        }
    }

    private fun ask(urgent: Boolean = false) {
        own.launch {
            turns.news.ask(urgent)
            wake.trySend(Unit)
        }
    }

    private fun networkChanged() {
        turns.moved()
        // Whether large files wait is also a matter of the network.
        keeper.noticed(emptySet())
        turns.news.ask()
        wake.trySend(Unit)
    }

    private fun noticed(topics: Set<Topic>) {
        keeper.noticed(topics)
        if (Topic.LOCK in topics) {
            // A locked store only looks for orders, whatever there was no room for.
            turns.news.pause.cut(byPerson = false)
            // While it was locked, news could not be stored.
            turns.news.ask(urgent = vault.unlocked.value)
        }
        if (Topic.LOCK in topics || Topic.OUTBOX in topics) wake.trySend(Unit)
    }
}
