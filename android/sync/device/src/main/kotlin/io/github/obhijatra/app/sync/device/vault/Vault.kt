// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.core.crypto.DamagedException
import io.github.obhijatra.app.core.crypto.MemoryKey
import io.github.obhijatra.app.core.crypto.lockBytes
import io.github.obhijatra.app.core.crypto.openBytes
import io.github.obhijatra.app.core.crypto.randomBytes
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code.DAMAGED
import io.github.obhijatra.app.sync.device.DeviceError.Code.NOT_FOUND
import io.github.obhijatra.app.sync.device.DeviceError.Code.OFFLINE_TOO_LONG
import io.github.obhijatra.app.sync.device.ServerFacts
import io.github.obhijatra.app.sync.device.phone.Phone
import io.github.obhijatra.app.sync.device.phone.Writer
import io.github.obhijatra.app.sync.device.sync.ItemKind
import io.github.obhijatra.app.sync.device.sync.Policy
import java.util.concurrent.CopyOnWriteArrayList
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.async
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.joinAll
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeoutOrNull

/** How long locking waits for a form to save its last answer. */
private const val SAVE_BEFORE_LOCK_MS = 5000L
private const val DAY = 24 * 3_600_000L

/**
 * One person's encrypted data on this phone. Everything but sending needs [unlock] first. There is one Vault for
 * a person at a time. All suspend functions may be called on the main thread; [work] is where they encrypt.
 */
class Vault internal constructor(
    val person: String,
    internal val registry: Registry,
    /** The version of the app. */
    app: String,
    work: CoroutineDispatcher
) {
    internal val phone: Phone = registry.phone
    private val c = VaultContext(person, app, phone, work)
    internal val db = c.db
    internal val writing = c.writing
    internal val changes = Changes(c)
    internal val outbox = Outbox(c)

    val files: Files = Files(c) { library.policy() }
    val rows: Rows = Rows(c, changes) { library.one(ItemKind.LIST, it) }
    val library: Library = Library(c, files, rows, Trust(registry, person)) { registry.person(person).seal }
    val records: Records = Records(c, files, library, changes)
    val lastAnswers: LastAnswers = LastAnswers(c, records, library)

    val unlocked: StateFlow<Boolean> = c.unlocked.asStateFlow()

    /** Which parts of the store have changed. Read again what you show whenever it names one of them. */
    val news: Flow<Set<Topic>> = c.news.topics

    private val savers = CopyOnWriteArrayList<suspend () -> Unit>()
    private val unlocking = Mutex()

    // ---- Locking ----

    /**
     * Opens the store. Throws WRONG_PIN (with the tries left and the time to wait), PIN_WAIT, PIN_LOCKED, or
     * OFFLINE_TOO_LONG when the server must be reached first.
     */
    suspend fun unlock(pin: String) = unlocking.withLock {
        // Before the PIN is looked at, so that this does not cost a try. News would not help a store that is
        // locked for good.
        val me = registry.person(person)
        val lost = me.wrapping == null || Pins.isPinLocked(me)
        if (!lost && offlineTooLong()) throw DeviceError(OFFLINE_TOO_LONG)
        val data = tryPin(pin)
        if (unlocked.value) {
            data.destroy()
        } else {
            c.open(Opened(data, c.off { indexKey(data) }))
            c.changed(Topic.LOCK)
        }
        try {
            rememberLength(pin)
            sweep()
        } catch (_: DeviceError) {
            // The person is in, and with a full disk that is what counts. Both are done again next time.
        }
    }

    /** Tries a PIN. The list of people says when the next try is allowed, so it hears of every one that counts. */
    private suspend fun tryPin(pin: String): MemoryKey {
        val before = registry.person(person).wrongPins
        try {
            return registry.pins.open(person, pin)
        } finally {
            withContext(NonCancellable) {
                if (registry.people().any { it.id == person && it.wrongPins != before }) c.changed(Topic.PEOPLE)
            }
        }
    }

    /** Lets open forms save, then forgets the keys. Goes on to its end even if the caller is cancelled. */
    suspend fun lock() = withContext(NonCancellable) {
        if (!unlocked.value) return@withContext
        // Not children of this one: a form that does not come to an end must not hold up the lock.
        val saving = CoroutineScope(currentCoroutineContext() + SupervisorJob())
        val saved = savers.map { saving.async { it() } }
        withTimeoutOrNull(SAVE_BEFORE_LOCK_MS) { saved.joinAll() }
        lockNow()
    }

    /** Forgets the keys at once. */
    fun lockNow() {
        if (c.open(null)) c.changed(Topic.LOCK)
    }

    /** Lets go of what is only kept to be quicker. For the moment when the phone is short of memory. */
    fun trim() = c.trim()

    /** Registers what must be saved before locking. Closing the result takes it back. */
    fun beforeLock(save: suspend () -> Unit): AutoCloseable {
        // A new object each time: the same function may be registered twice.
        val saver: suspend () -> Unit = { save() }
        savers += saver
        return AutoCloseable { savers -= saver }
    }

    /** Changes the PIN. A wrong old PIN counts like any wrong PIN. */
    suspend fun changePin(old: String, next: String) {
        pinProblem(next, policy().pinMin)?.let { throw DeviceError(it) }
        val data = tryPin(old)
        try {
            val cost = registry.person(person).wrapping?.cost ?: throw DeviceError(NOT_FOUND)
            val wrapping = registry.off { registry.pins.wrap(data, person, next, cost) }
            // Never bring back a key that a wipe has just removed.
            changePerson { if (it.wrapping != null) it.with(wrapping) else it }
        } finally {
            data.destroy()
        }
        try {
            rememberLength(next)
        } catch (_: DeviceError) {
            // The new PIN counts already, and nobody may think that it is still the old one.
        }
    }

    /** Written only when it changes, so that a store on a full disk can still be opened. */
    private suspend fun rememberLength(pin: String) {
        val length = normalisePin(pin).run { codePointCount(0, length) }.toString()
        if (library.setting(PIN_LENGTH) != length) library.setSetting(PIN_LENGTH, length)
    }

    /** True when the server now asks for a longer PIN than the person has. */
    suspend fun pinTooShort(): Boolean {
        val length = library.setting(PIN_LENGTH)?.toInt() ?: return false
        return length < policy().pinMin
    }

    /**
     * True when the server has not been heard from for longer than the administrator allows. It may have been told
     * meanwhile that this person must not see the data any more.
     */
    suspend fun offlineTooLong(): Boolean {
        val days = db.read { Meta.rules.get(it) }?.maxOfflineDays ?: 0
        if (days == 0) return false
        val all = registry.people()
        val me = all.find { it.id == person } ?: throw DeviceError(NOT_FOUND)
        // A server that lost this device may have given the person another account as well.
        val lost = me.refused == "unknown_device"
        val heard = all
            .filter {
                it.site == me.site && (isSamePerson(it, me) || it.id == me.heir || (lost && it.order > me.order))
            }
            .maxOf { maxOf(it.lastPull, it.createdAt) }
        return phone.now() - heard > days * DAY
    }

    /** The server that the person has joined. Throws LOCKED while the store is locked. */
    suspend fun server(): ServerFacts {
        c.opened()
        return personRow().run { ServerFacts(url, siteKeys.first().kid, device) }
    }

    /** What the administrator asks of this app. */
    suspend fun policy(): Policy = library.policy()

    /** The person's own wish that large files wait for Wi-Fi; it also counts while the store is locked. */
    suspend fun wifiOnly(): Boolean = db.read { Meta.wifiOnly.get(it) } ?: false

    suspend fun setWifiOnly(on: Boolean) {
        db.write { Meta.wifiOnly.put(it, on) }
        // Files that were waiting may go now.
        c.changed(Topic.SETTINGS, Topic.OUTBOX)
    }

    /**
     * True if large files, of records and of forms, wait for another network than the one the phone is on: the
     * administrator or the person wants that, and somebody pays for this one by the byte.
     */
    internal suspend fun holdsLargeFiles(): Boolean {
        val needWifi = db.read { Meta.rules.get(it)?.wifiOnly == true || Meta.wifiOnly.get(it) == true }
        return needWifi && phone.network.facts.value.metered
    }

    // ---- For the sync ----

    internal fun changed(vararg topics: Topic) = c.changed(*topics)

    /** How sending stands, from memory. */
    internal suspend fun ledger(): Ledger = c.ledger()

    /** These packages as they are now, in the order in which they were made, but for those that are gone. */
    internal suspend fun packages(briefs: List<PackageBrief>): List<PackageRow> = if (briefs.isEmpty()) {
        emptyList()
    } else {
        db.read { tx -> briefs.sortedBy { it.seq }.mapNotNull { Tables.outbox.get(tx, it.id) } }
    }

    /** Runs what takes a while away from the main thread. */
    internal suspend fun <T> off(work: suspend () -> T): T = c.off(work)

    /** Runs one piece of [work] of this name at a time. It must not ask for the same name again. */
    internal suspend fun <T> alone(what: String, work: suspend () -> T): T = c.alone(what, work)

    /** Throws STORAGE_FULL early when so many bytes will not fit. */
    internal fun ensureRoom(bytes: Long) = c.ensureRoom(bytes)

    /** The same for what is to be sent and for news, which need not leave as much as files do. */
    internal fun ensureRoomForNotes(bytes: Long) = c.ensureRoom(bytes, VaultContext.FOR_NOTES)

    internal suspend fun personRow(): PersonRow = registry.person(person)

    /** Changes what this phone keeps about the person and their server. */
    internal suspend fun changePerson(change: (PersonRow) -> PersonRow) = registry.change(person, change)

    /** Changes whom this phone believes at an address inside an office, for every enrolment at this site. */
    internal suspend fun changeOffice(change: (OfficeRow) -> OfficeRow) {
        val site = personRow().site
        registry.db.write { registry.changeOffice(it, site, change) }
    }

    /** Notes that the server has just shown that this device may go on. */
    internal suspend fun heard() = changePerson { it.copy(lastPull = phone.now()) }

    /**
     * Lets earlier enrolments at this site trust the site's keys of this one for their receipts: the server signs
     * with them now, whatever became of the older key.
     */
    internal suspend fun shareSiteKeys() = registry.db.write { tx ->
        val me = Tables.people.get(tx, person) ?: return@write
        // A later code may have brought another key before this enrolment had its PIN. Then this one counts here alone.
        val counted = me.siteKeys.filter { it in me.office.keys }
        for (row in Tables.people.all(tx).filter { it.site == me.site && it.order < me.order }) {
            val fresh = counted - row.siteKeys.toSet() - row.laterKeys.toSet()
            if (fresh.isNotEmpty()) Tables.people.put(tx, row.copy(laterKeys = row.laterKeys + fresh))
        }
    }

    /**
     * Makes everything that was encrypted here unreadable for good, and locks. The outbox stays, with the key for
     * requests: finished records can still be handed in. May be done again if it was broken off.
     */
    internal suspend fun forgetKeys() {
        val record = personRow().recordKey
        changePerson { it.with(null).copy(recordKey = null, names = PersonRow.none) }
        lockNow()
        try {
            destroyKeys(record)
        } catch (_: DeviceError) {
            // Without the wrapped key they open nothing. Registry.sweepKeys() deletes them later.
        }
    }

    /**
     * Locks, and deletes the keys that the phone holds for this person, without a note of it. Nobody can open the
     * store any more then, whatever is still in it.
     */
    internal suspend fun destroyKeys() = destroyKeys(personRow().recordKey)

    private suspend fun destroyKeys(record: String?) {
        lockNow()
        registry.off { listOfNotNull(Pins.factorOf(person), record).forEach(phone.keys::delete) }
    }

    internal suspend fun close() {
        lockNow()
        db.close()
    }

    // ---- Housekeeping ----

    /** The key for file names: random, stored under the data key, made at the first unlock. */
    private suspend fun indexKey(data: MemoryKey): MemoryKey {
        val place = c.place("settings", INDEX_KEY)
        val box = db.read { Tables.settings.get(it, INDEX_KEY) }?.box ?: run {
            val fresh = SettingRow(INDEX_KEY, lockBytes(data, place, randomBytes(INDEX_KEY_SIZE)))
            db.write { Tables.settings.put(it, fresh) }
            fresh.box
        }
        val raw = try {
            openBytes(data, place, box)
        } catch (e: DamagedException) {
            throw DeviceError(DAMAGED, cause = e)
        }
        return MemoryKey.of(raw).also { raw.fill(0) }
    }

    /**
     * Deletes what an app that died left half done: files without a record, and sealed bytes without a package.
     * Skipped while anybody is writing.
     */
    internal suspend fun sweep() = writing.sweep {
        db.write { tx ->
            sweepFiles(tx)
            sweepSealed(tx)
        }
    }

    /** Only a draft can have a file that is not here in full; those of a record that is not here are all litter. */
    private fun sweepFiles(tx: Writer) {
        val strays = "SELECT DISTINCT owner FROM files WHERE owner <> ? AND owner NOT IN (SELECT id FROM records)"
        for (owner in tx.query(strays, LIBRARY) { it.text(0) }) Files.deleteOf(tx, owner)
        for (draft in Tables.records.keysBy(tx, "state", RecordState.DRAFT.key)) {
            Tables.files.by(tx, "owner", draft).filter { !it.complete }.forEach { Files.delete(tx, it.id) }
        }
    }

    private fun sweepSealed(tx: Writer) {
        // Nearly always the bytes have the name of their package. For any others all packages have to be read.
        val strays = "SELECT DISTINCT name FROM sealed WHERE name NOT IN (SELECT id FROM outbox) " +
            "AND name NOT IN (SELECT id FROM kept)"
        val names = tx.query(strays) { it.text(0) }.toMutableSet()
        for (table in listOf(Tables.outbox, Tables.kept)) if (names.isNotEmpty()) table.each(tx) { names -= it.bytes }
        for (name in names) Tables.sealed.delete(tx, name)
    }

    private companion object {
        const val PIN_LENGTH = "pin-length"
        const val INDEX_KEY = "key:index"
        const val INDEX_KEY_SIZE = 32
    }
}
