// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.Person
import io.github.obhijatra.app.sync.device.vault.PersonRow
import io.github.obhijatra.app.sync.device.vault.Pins
import io.github.obhijatra.app.sync.device.vault.Registry
import io.github.obhijatra.app.sync.device.vault.Tables
import java.text.Collator
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withTimeoutOrNull
import kotlinx.serialization.Serializable
import kotlinx.serialization.Transient

/** Names for the lock screen, which must be readable before anybody has typed a PIN. */
@Serializable
internal class Names(val person: String, val site: String, @Transient val damaged: Boolean = false)

private val noNames = Names("", "")
private val damagedNames = Names("", "", damaged = true)

/** Who uses this phone, for screens. */
internal class PeopleList(private val registry: Registry) {
    private val shown = MutableStateFlow(emptyList<Person>())
    val people: StateFlow<List<Person>> = shown.asStateFlow()

    private val showing = Mutex()
    private val stale = Channel<Unit>(Channel.CONFLATED)

    /** Something about people has changed; [keep] shows it soon. */
    fun changed() {
        stale.trySend(Unit)
    }

    suspend fun show() = showing.withLock {
        val rows = registry.people()
        val list = rows.map { row ->
            val names = namesOf(row)
            Person(
                id = row.id,
                name = names.person,
                siteName = names.site,
                nameDamaged = names.damaged,
                pinLocked = Pins.isPinLocked(row),
                waitMs = registry.pins.waitLeft(row),
                triesLeft = Pins.triesLeft(row),
                leftover = row.wrapping == null || isReplaced(row, rows),
                refused = row.refused,
                newer = heirOf(row, rows)?.id.orEmpty()
            )
        }
        shown.value = list.sortedWith(compareBy(Collator.getInstance()) { it.name })
    }

    /** Shows people again when something about them has changed, or when a PIN may be tried again. */
    suspend fun keep() {
        while (true) {
            val wait = people.value.map { it.waitMs }.filter { it > 0 }.minOrNull()
            if (wait == null) stale.receive() else withTimeoutOrNull(wait) { stale.receive() }
            try {
                show()
            } catch (_: DeviceError) {
                // The old list stays until the next change.
                stale.receive()
                changed()
            }
        }
    }

    /** The name under which this phone knows a site, or its address while the name cannot be read. */
    suspend fun siteName(site: String): String {
        val rows = registry.people().filter { it.site == site }.sortedByDescending { it.order }
        val begun = registry.db.read { Tables.enrolments.all(it) }.filter { it.granted?.site == site }
        val names = rows.map { namesOf(it).site } + begun.mapNotNull { it.granted?.siteName }
        return names.find { it.isNotEmpty() } ?: (rows.map { it.url } + begun.map { it.url }).firstOrNull().orEmpty()
    }

    suspend fun lock(person: String, names: Names): ByteArray =
        registry.lock(placeOf(person), Names.serializer(), names)

    suspend fun namesOf(row: PersonRow): Names {
        if (row.wrapping == null) return noNames
        return try {
            registry.open(placeOf(row.id), Names.serializer(), row.names)
        } catch (e: DeviceError) {
            when (e.code) {
                // Behind a locked screen the phone may not give out the key. Device.shown() asks again.
                Code.KEYS_UNAVAILABLE -> noNames

                Code.DAMAGED -> damagedNames

                else -> throw e
            }
        }
    }

    private fun placeOf(person: String) = "people|$person|names"
}
