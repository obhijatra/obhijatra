// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.each
import io.github.obhijatra.app.sync.device.ifRoom
import io.github.obhijatra.app.sync.device.vault.Outcome
import io.github.obhijatra.app.sync.device.vault.Tables
import io.github.obhijatra.app.sync.device.vault.Topic
import io.github.obhijatra.app.sync.device.vault.Vault

/**
 * Stores what the server has made of packages. Without room for that it is remembered until the app ends: otherwise
 * the same contents would go again at every chance, and be paid for each time.
 */
internal class Receipts(private val vault: Vault) {
    private val unstored = LinkedHashMap<String, Outcome>()

    /** Packages that the server has dealt with, although the store does not say so. */
    val waiting: Set<String> get() = unstored.keys

    /** If this throws, it is stored later. */
    suspend fun store(id: String, outcome: Outcome) {
        unstored[id] = outcome
        val outboxOnly = vault.personRow().wrapping == null
        val holder = vault.db.write { tx ->
            Tables.outbox.get(tx, id)?.recordIn.also { settlePackage(tx, id, outcome, outboxOnly) }
        }
        unstored -= id
        vault.changed(Topic.RECORDS, Topic.ROWS)
        // Some forms want no copy of a record kept once it is sent, and the connection may break before the round ends.
        ifRoom { vault.records.purge() }
        // The record is in another store of this person, which has to hear about it.
        if (!holder.isNullOrEmpty()) vault.changed(Topic.PEOPLE)
    }

    /** Stores what there was no room for. Returns the fault if there still is none. */
    suspend fun catchUp(): DeviceError? = each(unstored.toList()) { (id, outcome) -> store(id, outcome) }
}
