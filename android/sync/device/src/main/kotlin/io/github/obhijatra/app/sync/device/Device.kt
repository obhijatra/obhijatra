// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device

import io.github.obhijatra.app.core.crypto.shortFingerprint
import io.github.obhijatra.app.core.crypto.uuid
import io.github.obhijatra.app.sync.device.phone.Phone
import io.github.obhijatra.app.sync.device.sync.ClientInfo
import io.github.obhijatra.app.sync.device.sync.Enrolling
import io.github.obhijatra.app.sync.device.sync.EnrolmentLink
import io.github.obhijatra.app.sync.device.sync.LOST_DEVICE
import io.github.obhijatra.app.sync.device.sync.Move
import io.github.obhijatra.app.sync.device.sync.Names
import io.github.obhijatra.app.sync.device.sync.Order
import io.github.obhijatra.app.sync.device.sync.PeopleList
import io.github.obhijatra.app.sync.device.sync.Policy
import io.github.obhijatra.app.sync.device.sync.adoptPackages
import io.github.obhijatra.app.sync.device.sync.describeSite
import io.github.obhijatra.app.sync.device.sync.heirOf
import io.github.obhijatra.app.sync.device.sync.holdingsOf
import io.github.obhijatra.app.sync.device.sync.isReplaced
import io.github.obhijatra.app.sync.device.sync.mayBeEarlier
import io.github.obhijatra.app.sync.device.sync.mustHearOf
import io.github.obhijatra.app.sync.device.sync.needOpen
import io.github.obhijatra.app.sync.device.sync.passOn
import io.github.obhijatra.app.sync.device.sync.rescue
import io.github.obhijatra.app.sync.device.sync.strip
import io.github.obhijatra.app.sync.device.vault.EnrolmentRow
import io.github.obhijatra.app.sync.device.vault.PersonRow
import io.github.obhijatra.app.sync.device.vault.Pins
import io.github.obhijatra.app.sync.device.vault.Registry
import io.github.obhijatra.app.sync.device.vault.Tables
import io.github.obhijatra.app.sync.device.vault.Topic
import io.github.obhijatra.app.sync.device.vault.Vault
import io.github.obhijatra.app.sync.device.vault.chooseCost
import io.github.obhijatra.app.sync.device.vault.isSamePerson
import io.github.obhijatra.app.sync.device.vault.openVaultStore
import io.github.obhijatra.app.sync.device.vault.personOf
import io.github.obhijatra.app.sync.device.vault.pinProblem
import java.util.concurrent.atomic.AtomicBoolean
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Job
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.job
import kotlinx.coroutines.launch
import kotlinx.coroutines.plus
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull

/** So long the person waits at most until an earlier store has heard whether the server knows it. */
private const val ANSWER_WITHIN_MS = 10_000L

/**
 * Everything the app keeps on this phone: who uses it, and a [SyncEngine] for each. One for the whole app, also for
 * its background work. All suspend functions may be called on the main thread.
 *
 * Long work runs in [scope], which should live as long as the app does.
 */
class Device(phone: Phone, scope: CoroutineScope, private val options: DeviceOptions) {
    private class Open(val engine: SyncEngine, val listening: Job)

    private val own = scope + SupervisorJob(scope.coroutineContext[Job]) + options.work
    private val registry = Registry(phone, options.work)
    private val phone = registry.phone
    private val enrolling = Enrolling(registry, options.about, options.version)

    private val open = HashMap<String, Open>()
    private val opening = Mutex()

    /** Lets one at a time move things between stores. */
    private val moving = Mutex()
    private val preparing = Mutex()
    private var prepared = false
    private val watching = AtomicBoolean()

    private val list = PeopleList(registry)

    // ---- People ----

    /** Who uses this phone, by name. Known once [start] has returned. */
    val people: StateFlow<List<Person>> = list.people

    // ---- Joining a server ----

    /**
     * Asks the server of a typed code who it is. The person then compares the fingerprint with the administrator's
     * screen, and only after that may [enrol] send the code. A link from a QR code has the fingerprint in it and
     * needs no such step.
     */
    suspend fun findSite(link: EnrolmentLink): FoundSite = registry.off {
        val site = describeSite(phone, link.url, link.fingerprint)
        val id = site.descriptor.id
        val isNew = registry.isNewKey(id, site.key)
        FoundSite(
            name = site.descriptor.name,
            url = link.url,
            fingerprint = shortFingerprint(site.key.kid),
            link = link.copy(fingerprint = site.key.kid),
            newKey = if (isNew) NewKey(id, site.key.kid, knownAs = list.siteName(id)) else null
        )
    }

    /**
     * Trades a code for an account. Throws NOT_COMPARED for a link without a fingerprint, and NEW_KEY if the site has
     * a key that this phone does not expect there: then [findSite] says what to ask the person, and [accepted] is
     * that, after a yes. Until then nothing has changed on this phone, and the code has not left it.
     */
    suspend fun enrol(link: EnrolmentLink, accepted: NewKey? = null): Enrolment = registry.off {
        prepare()
        checkNotNull(describe(enrolling.enrol(link, accepted)))
    }

    /** Enrolments that were accepted and still lack a PIN, because the app was closed in between. */
    suspend fun unfinished(): List<Enrolment> = enrolling.all().mapNotNull(::describe)

    /** Drops an enrolment that is not finished. */
    suspend fun cancelEnrolment(id: String) = registry.off { enrolling.forget(id) }

    private fun describe(row: EnrolmentRow): Enrolment? = row.granted?.let { Enrolment(row.id, it.person, it.siteName) }

    /** Ends an enrolment by making the person's encrypted store. The engine it returns is unlocked and running. */
    suspend fun createVault(enrolment: String, pin: String): SyncEngine = registry.off {
        pinProblem(pin, Policy().pinMin)?.let { throw DeviceError(it) }
        prepare()
        val row = enrolling.get(enrolment) ?: throw DeviceError(DeviceError.Code.NOT_FOUND)
        val person = newPerson(row, pin)
        registry.db.write { tx ->
            // Nothing there: somebody pressed the button twice. And something may have been learned of the site since.
            val granted = Tables.enrolments.get(tx, enrolment)?.granted
                ?: throw DeviceError(DeviceError.Code.NOT_FOUND)
            val last = Tables.people.all(tx).maxOfOrNull { it.order } ?: 0
            registry.settle(tx, granted.site, granted.office)
            Tables.people.put(tx, person.copy(order = last + 1, office = granted.office))
            Tables.enrolments.delete(tx, enrolment)
        }
        val engine = engine(person.id)
        engine.vault.unlock(pin)
        engine.vault.shareSiteKeys()
        quietly { together() }
        engine.start()
        list.show()
        engine
    }

    private suspend fun newPerson(row: EnrolmentRow, pin: String): PersonRow {
        val granted = row.granted ?: throw DeviceError(DeviceError.Code.NOT_FOUND)
        val id = uuid()
        val lock = registry.pins.newLock(id, pin, options.pinCost ?: chooseCost())
        return PersonRow(
            id = id,
            site = granted.site,
            url = row.url,
            firstUrl = granted.siteUrl,
            announced = granted.siteUrl,
            siteKeys = listOf(granted.siteKey),
            seal = granted.seal,
            siteIat = granted.siteIat,
            device = granted.device,
            account = granted.account,
            requestKey = row.requestKey,
            recordKey = row.recordKey,
            order = 0,
            createdAt = phone.now(),
            office = granted.office,
            names = list.lock(id, Names(granted.person, granted.siteName))
        ).with(lock)
    }

    // ---- Joining again ----

    /**
     * Stores of earlier enrolments from which this person can bring something over, or in which something of theirs
     * is lost because of too many wrong PINs. Ask after [createVault] and after unlocking. Finished records of the
     * same account need no answer: they are sent in any case.
     */
    suspend fun earlier(person: String): List<Earlier> = registry.off {
        val rows = registry.people()
        val me = rows.find { it.id == person } ?: throw DeviceError(DeviceError.Code.NOT_FOUND)
        rows.filter { mayBeEarlier(it, me, rows) }.sortedByDescending { it.order }.mapNotNull { old ->
            val held = holdingsOf(engine(old.id).vault)
            if (!mustHearOf(old, me, held)) return@mapNotNull null
            val names = list.namesOf(old)
            Earlier(
                id = old.id,
                name = names.person,
                siteName = names.site,
                sameAccount = isSamePerson(old, me),
                canOpen = old.wrapping != null && !Pins.isPinLocked(old),
                triesLeft = Pins.triesLeft(old),
                waiting = held.packages.size,
                finishedFrom = held.packages.minOfOrNull { it.createdAt } ?: 0,
                finishedTo = held.packages.maxOfOrNull { it.createdAt } ?: 0,
                drafts = held.drafts,
                agreed = old.heir == person
            )
        }
    }

    /** Opens an earlier store with its own PIN. Throws like [Vault.unlock]. */
    suspend fun openEarlier(earlier: String, pin: String) = engine(earlier).vault.unlock(pin)

    /**
     * Brings an earlier store over, after the person has said that it is theirs: drafts, records that were sent, and
     * changes of lists. Both stores must be open. Then the old one is deleted, or kept without anything readable
     * until its finished records are handed in. [withoutPin] brings over only finished records; the rest stays, in
     * case the PIN is found again. If no PIN opens it any more, this notes that the person knows it, and the rest is
     * deleted at a later start. If this is interrupted, call it again. Throws OPEN_ELSEWHERE when a draft is open on
     * another screen, DAMAGED when something cannot be read any more, and STORAGE_FULL when there was no room for
     * something. That has stayed then, and everything else has moved.
     */
    suspend fun bringOver(
        earlier: String,
        person: String,
        withoutPin: Boolean = false,
        onProgress: (done: Long, total: Long) -> Unit = { _, _ -> }
    ) = registry.off {
        val rows = registry.people()
        val old = rows.find { it.id == earlier }
        val me = rows.find { it.id == person }
        if (old == null || me == null || !mayBeEarlier(old, me, rows)) throw DeviceError(DeviceError.Code.NOT_FOUND)
        val from = engine(earlier).vault
        val to = engine(person)
        if (!withoutPin) needOpen(from, to.vault)
        moving.withLock {
            setHeir(earlier, person)
            val isLost = hearLast(old)
            // One that cannot move now is tried again at every start, and must not keep the rest here.
            if (isLost) each(listOf(from)) { adoptPackages(it, to.vault) }
            // It may just have heard an order to wipe it. Then nothing is left but what it still hands in.
            if (withoutPin || registry.person(earlier).wrapping == null) return@withLock
            to.vault.library.trust.takeOver(old)
            Move(from, to.vault, about().takeIf { isLost }).contents(onProgress)
            if (!eraseIfSent(earlier)) strip(from)
        }
        list.show()
        to.askForNews()
    }

    /**
     * Asks the server about an earlier device: after the move there is nobody left to ask. One that has not been refused
     * may not have asked since the server was set up again. An order to send its records once more may have waited for
     * the PIN, and is carried out before they leave. True if the server does not know this device any more.
     */
    private suspend fun hearLast(old: PersonRow): Boolean {
        val engine = engine(old.id)
        var orders = emptyList<Order>()
        if (old.refused.isEmpty()) {
            quietly { orders = withTimeoutOrNull(ANSWER_WITHIN_MS) { engine.askIfKnown() }.orEmpty() }
        }
        // This may take longer than an answer, so it is not cut short.
        engine.obey(orders)
        return registry.person(old.id).refused == LOST_DEVICE
    }

    /** The person has said that an earlier store is not theirs. It is not offered to them again. */
    suspend fun notSame(earlier: String, person: String) = registry.off {
        engine(earlier).vault.lock()
        registry.change(person) { it.copy(strangers = it.strangers - earlier + earlier) }
    }

    /** Notes which store takes over from this one, also for those that were to go into this one. */
    private suspend fun setHeir(earlier: String, heir: String) = registry.db.write { tx ->
        for (row in Tables.people.all(tx).filter { it.id == earlier || it.heir == earlier }) {
            Tables.people.put(tx, row.copy(heir = heir))
        }
    }

    // ---- Working ----

    /** The engine of one person: their store, and sending and receiving. The same one every time. */
    suspend fun engine(person: String): SyncEngine = opening.withLock {
        open.getOrPut(person) {
            val row = registry.person(person)
            val vault = Vault(person, registry, options.version, options.work)
            // If this is interrupted, the engine asks again after the next start.
            val isOver = { own.launch { quietly { moving.withLock { eraseIfSent(person) } } }.let {} }
            Open(SyncEngine(vault, row, own, options.work, ::about, isOver), listen(vault))
        }.engine
    }

    private fun about() = ClientInfo(options.version, options.about.os, options.language())

    /** Hears when something about a person has changed that may concern the other stores as well. */
    private fun listen(vault: Vault): Job = own.launch(start = CoroutineStart.UNDISPATCHED) {
        vault.news.collect { topics ->
            if (Topic.PEOPLE !in topics) return@collect
            list.changed()
            // If this fails, the next refusal or the next start tries again.
            quietly { together() }
        }
    }

    /**
     * Starts the engines of everyone, so that sealed records of all people on this phone are sent, whoever is using
     * it. Call when the app opens; once more does no harm.
     */
    suspend fun start() = registry.off {
        prepare()
        // A fault in one store must not keep the others from working.
        quietly { together() }
        quietly { clearReplaced() }
        for (row in registry.people()) engine(row.id).start()
        list.show()
        if (watching.compareAndSet(false, true)) own.launch { list.keep() }
        Unit
    }

    /** The app is on the screen again: stores that were open for too long lock now, and news are fetched. */
    fun shown() {
        list.changed()
        own.launch { opening.withLock { open.values.toList() }.forEach { it.engine.shown() } }
    }

    /**
     * Sends what is waiting for everyone on this phone and checks in when that is due, without a PIN. Returns when
     * nothing is left to do now or the connection is not good enough. Safe while the app is open, and when it is
     * cancelled: whatever was sent stays sent.
     */
    suspend fun sendInBackground(): BackgroundResult = registry.off {
        prepare()
        quietly { together() }
        val ends = coroutineScope {
            registry.people().map { row -> async { runInBackground(row.id) } }.awaitAll()
        }
        // What was heard now may concern the store of a later enrolment.
        quietly { together() }
        ends.maxOrNull() ?: BackgroundResult.DONE
    }

    private suspend fun runInBackground(person: String): BackgroundResult = try {
        engine(person).runInBackground()
    } catch (e: DeviceError) {
        // The person was removed meanwhile, or the store cannot be read now.
        if (e.isCode(DeviceError.Code.NOT_FOUND)) BackgroundResult.DONE else BackgroundResult.LATER
    }

    /** Ends everything, for good: after this another Device must be made. */
    suspend fun stop() = withContext(NonCancellable) {
        own.coroutineContext.job.cancelAndJoin()
        opening.withLock {
            open.values.forEach { it.engine.vault.close() }
            open.clear()
        }
        registry.db.close()
    }

    /** Removes a person and their data from this phone. Throws UNSENT_RECORDS while records wait to be sent. */
    suspend fun remove(person: String) = registry.off {
        // Drafts are the person's own to delete; finished records belong to the organisation.
        if (!moving.withLock { eraseIfSent(person) }) throw DeviceError(DeviceError.Code.UNSENT_RECORDS)
    }

    /** False if finished records are still waiting there. Needs the lock [moving], so that none can come in now. */
    private suspend fun eraseIfSent(person: String): Boolean {
        val engine = engine(person)
        if (holdingsOf(engine.vault).packages.isNotEmpty()) return false
        // The record of a package may have moved, and only this store knows yet that the server has it.
        passOn(engine.vault, registry.people()) { engine(it).vault }
        withContext(NonCancellable) { erase(person, engine) }
        return true
    }

    private suspend fun erase(person: String, engine: SyncEngine) {
        val row = registry.person(person)
        registry.db.write { Tables.people.delete(it, person) }
        opening.withLock { open.remove(person) }?.listening?.cancel()
        engine.stop()
        engine.vault.lockNow()
        engine.vault.db.destroy()
        for (key in listOfNotNull(row.requestKey, row.recordKey, Pins.factorOf(person))) {
            // The next start of the app deletes what stays behind now.
            quietly { phone.keys.delete(key) }
        }
        list.show()
    }

    // ---- Housekeeping ----

    /** Cleans up after an app that died, before anything else is done here. */
    private suspend fun prepare() = preparing.withLock {
        if (prepared) return@withLock
        // What cannot be deleted now is found again at the next start.
        quietly {
            val known = registry.people().map { it.id }.toSet()
            for (name in phone.databases.names()) {
                val person = personOf(name) ?: continue
                if (person !in known) openVaultStore(phone.databases, person).destroy()
            }
            registry.sweepKeys()
        }
        prepared = true
    }

    private suspend fun together() = moving.withLock { rescue(registry.people()) { engine(it).vault } }

    /**
     * Deletes stores of people who have a newer one, if nobody can open them any more or nothing is left. Drafts that
     * are lost with their PIN stay until the person has heard of it; see [earlier].
     */
    private suspend fun clearReplaced() = moving.withLock {
        val rows = registry.people()
        each(rows.filter { heirOf(it, rows) != null }) { row ->
            val held = holdingsOf(engine(row.id).vault)
            val isKnown = held.drafts == 0 || row.heir.isNotEmpty()
            if (held.isEmpty || (isReplaced(row, rows) && isKnown)) eraseIfSent(row.id)
        }?.let { throw it }
    }

    /** For work that is done again anyway if it fails. */
    private inline fun quietly(work: () -> Unit) {
        try {
            work()
        } catch (_: DeviceError) {
            // See above.
        }
    }
}
