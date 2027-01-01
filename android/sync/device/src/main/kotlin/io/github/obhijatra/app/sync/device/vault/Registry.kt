// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.core.crypto.DamagedException
import io.github.obhijatra.app.core.crypto.Jwk
import io.github.obhijatra.app.core.crypto.MemoryKey
import io.github.obhijatra.app.core.crypto.lockBytes
import io.github.obhijatra.app.core.crypto.openBytes
import io.github.obhijatra.app.core.crypto.text
import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code.DAMAGED
import io.github.obhijatra.app.sync.device.DeviceError.Code.KEYS_UNAVAILABLE
import io.github.obhijatra.app.sync.device.DeviceError.Code.NOT_FOUND
import io.github.obhijatra.app.sync.device.phone.Phone
import io.github.obhijatra.app.sync.device.phone.Reader
import io.github.obhijatra.app.sync.device.phone.Writer
import io.github.obhijatra.app.sync.device.sync.FormItem
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import kotlinx.serialization.KSerializer
import kotlinx.serialization.Serializable

/**
 * Who uses this phone. One for the whole app; every [Vault] shares it.
 *
 * It also has the phone's own key, for the little that has to be read without a PIN and still says something:
 * the names on the lock screen, which form an unsent record belongs to, and the keys that a person has
 * accepted. That key is made from one that the phone's key store does not give out, so a copy of the files is
 * of no use elsewhere.
 */
internal class Registry(phone: Phone, private val work: CoroutineDispatcher) {
    val phone: Phone = PhoneWithErrors(phone)
    val db = openRegistry(this.phone.databases)
    val pins = Pins(this)

    /** One change of accepted keys at a time; see Trust. */
    val trusting = Mutex()
    private val making = Mutex()

    @Volatile
    private var phoneKey: MemoryKey? = null

    suspend fun people(): List<PersonRow> = db.read { Tables.people.all(it) }

    suspend fun person(id: String): PersonRow = db.read { Tables.people.get(it, id) } ?: throw DeviceError(NOT_FOUND)

    /** Changes what this phone keeps about a person and their server, if they are still there. */
    suspend fun change(id: String, change: (PersonRow) -> PersonRow) = db.write { tx ->
        val row = Tables.people.get(tx, id)
        val next = row?.let(change)
        if (next != null && next !== row) Tables.people.put(tx, next)
    }

    /**
     * Changes whom this phone believes at an address inside an office, in every row of this site at once: also in an
     * enrolment that lacks its PIN yet, and in what is left of a store that was wiped.
     */
    fun changeOffice(tx: Writer, site: String, change: (OfficeRow) -> OfficeRow) {
        for (row in Tables.people.all(tx).filter { it.site == site }) {
            val next = change(row.office)
            if (next != row.office) Tables.people.put(tx, row.copy(office = next))
        }
        for (row in Tables.enrolments.all(tx)) {
            val granted = row.granted?.takeIf { it.site == site } ?: continue
            val next = change(granted.office)
            if (next != granted.office) Tables.enrolments.put(tx, row.copy(granted = granted.copy(office = next)))
        }
    }

    /** Notes what a server has granted. Nothing changes for the others at the site yet; see [settle]. */
    suspend fun grant(row: EnrolmentRow, granted: Granted): EnrolmentRow = db.write { tx ->
        val offices = Tables.people.all(tx).map { it.office } +
            Tables.enrolments.all(tx).mapNotNull { it.granted?.office }
        val number = 1 + (offices.maxOfOrNull { it.number } ?: 0)
        val done = row.copy(granted = granted.copy(office = granted.office.copy(number = number)))
        done.also { Tables.enrolments.put(tx, it) }
    }

    /**
     * This enrolment is finished. A new code says anew whom to believe, also for those who joined the same site before.
     * Not earlier: somebody who gives up before there is a PIN leaves everything to the others as it was. What a later
     * code has brought stays. So does a key that counts only since this code was sent: nobody has said yes to another
     * in its place. Returns whom the new person believes.
     */
    fun settle(tx: Writer, granted: Granted): OfficeRow {
        val now = officeOfPeople(tx, granted.site)
        if (now != null && now.keys.none { it == granted.siteKey || it in granted.instead }) return now
        changeOffice(tx, granted.site) { if (it.number < granted.office.number) granted.office else it }
        return granted.office
    }

    /**
     * The keys that count at this site now, among them one that was announced; none if nobody has enrolled there. What
     * is left of a store that was wiped counts as well, because its sealed records depend on that. An enrolment that is
     * not finished counts as long as there is no other.
     */
    suspend fun keysAt(site: String): List<Jwk> = db.read { tx ->
        val begun = Tables.enrolments.all(tx).mapNotNull { row -> row.granted?.takeIf { it.site == site }?.office }
        (officeOfPeople(tx, site) ?: begun.maxByOrNull { it.number })?.keys.orEmpty()
    }

    /** They all have the same one. */
    private fun officeOfPeople(tx: Reader, site: String): OfficeRow? =
        Tables.people.all(tx).find { it.site == site }?.office

    suspend fun <T> off(task: suspend () -> T): T = withContext(work) { task() }

    /** Encrypts with the phone's own key. [place] names the value: what it is, and whose. */
    suspend fun <T> lock(place: String, serializer: KSerializer<T>, value: T): ByteArray = off {
        lockBytes(phoneKey(), PLACE + place, rowJson.encodeToString(serializer, value).utf8())
    }

    suspend fun <T> open(place: String, serializer: KSerializer<T>, box: ByteArray): T = off {
        val plain = try {
            openBytes(phoneKey(), PLACE + place, box)
        } catch (e: DamagedException) {
            throw DeviceError(DAMAGED, cause = e)
        }
        rowJson.decodeFromString(serializer, text(plain))
    }

    /** Notes next to a sealed record which form it is of, readable when its store cannot be opened. */
    suspend fun lockForm(form: FormItem): ByteArray =
        lock(ABOUT, FormVersion.serializer(), FormVersion(form.project, form.xmlFormId, form.version))

    suspend fun openForm(box: ByteArray): FormVersion = open(ABOUT, FormVersion.serializer(), box)

    /**
     * Deletes keys that belong to nobody any more: the app may have died, or the key store failed, between
     * forgetting a person and deleting their keys. Only for the start of the app, before anybody can join.
     */
    suspend fun sweepKeys() = off {
        val needed = db.read { tx ->
            Tables.people.all(tx).flatMap { listOf(it.requestKey, it.recordKey, Pins.factorOf(it.id)) } +
                Tables.enrolments.all(tx).flatMap { listOf(it.requestKey, it.recordKey) }
        }.toSet() + PHONE_KEY
        for (name in phone.keys.names()) if (name !in needed) phone.keys.delete(name)
    }

    private suspend fun phoneKey(): MemoryKey = phoneKey ?: making.withLock {
        phoneKey ?: run {
            val label = "obhijatra/registry/v1".utf8()
            val raw = phone.keys.factor(PHONE_KEY, label) ?: run {
                phone.keys.createFactor(PHONE_KEY, onlyUnlocked = false)
                phone.keys.factor(PHONE_KEY, label) ?: throw DeviceError(KEYS_UNAVAILABLE)
            }
            MemoryKey.of(raw).also {
                raw.fill(0)
                phoneKey = it
            }
        }
    }

    private companion object {
        const val PHONE_KEY = "phone/names"
        const val PLACE = "obhijatra/1|"
        const val ABOUT = "outbox|about"
    }
}

/** What makes a version of a form the same one on a server that gives everything new IDs. */
@Serializable
internal data class FormVersion(val project: String, val xmlFormId: String, val version: String)
