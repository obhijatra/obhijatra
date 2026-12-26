// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.core.crypto.StretchCost
import io.github.obhijatra.app.core.crypto.jwk
import io.github.obhijatra.app.core.crypto.uuid
import io.github.obhijatra.app.sync.device.phone.TestIdentity
import io.github.obhijatra.app.sync.device.phone.TestKey
import io.github.obhijatra.app.sync.device.phone.TestPhone
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers

const val GOOD_PIN = "482915"
const val BAD_PIN = "135790"

/** A PIN check that takes no time. */
val cheapCost = StretchCost(memory = 64, passes = 1, lanes = 1)

/** The key of every made-up site; making one takes a moment. */
val siteIdentity: TestIdentity by lazy { TestIdentity.make() }

/** The people on a made-up phone, without a server: what joining does is done here by hand. */
internal class TestStore(val phone: TestPhone, private val work: CoroutineDispatcher = Dispatchers.Unconfined) {
    var registry = Registry(phone, work)
        private set

    /** Lets somebody join, with [GOOD_PIN]. Returns their ID on this phone. */
    suspend fun addPerson(name: String = "person-1", change: (PersonRow) -> PersonRow = { it }): String {
        val id = "$name-${uuid()}"
        val row = PersonRow(
            id = id,
            site = "site-1",
            url = "https://survey.example.org",
            firstUrl = "",
            announced = "",
            siteKeys = listOf(TestKey.make().jwk),
            seal = listOf(siteIdentity.recipient),
            siteIat = 0,
            device = "device-of-$name",
            account = "account-of-$name",
            requestKey = "$id/request",
            recordKey = "$id/record",
            order = registry.people().size + 1L,
            createdAt = phone.now()
        )
        phone.keys.createSigningKey(row.requestKey)
        row.recordKey?.let(phone.keys::createSigningKey)
        val complete = change(row.with(registry.pins.newLock(id, GOOD_PIN, cheapCost)))
        registry.db.write { Tables.people.put(it, complete) }
        return id
    }

    /** The store of a person, locked. */
    fun vault(person: String) = Vault(person, registry, APP, work)

    /** The app has died, or was closed, and starts again. Whoever has an old [Vault] must ask for a new one. */
    fun restart() {
        phone.appDied()
        registry = Registry(phone, work)
    }

    companion object {
        /** The version of the app. */
        const val APP = "0.1.0"
    }
}
