// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.vault.PackageRow
import io.github.obhijatra.app.sync.device.vault.PersonRow
import io.github.obhijatra.app.sync.device.vault.Pins
import io.github.obhijatra.app.sync.device.vault.RecordState
import io.github.obhijatra.app.sync.device.vault.Tables
import io.github.obhijatra.app.sync.device.vault.Vault
import io.github.obhijatra.app.sync.device.vault.isSamePerson
import io.github.obhijatra.app.sync.device.vault.isUnsent
import io.github.obhijatra.app.sync.device.vault.newerOf

// What the stores of several enrolments on one phone have to do with each other.

/** The newest store of the same person: by the same account, or because they said so. */
internal fun heirOf(row: PersonRow, all: List<PersonRow>): PersonRow? {
    val next = all.find { it.id == row.heir } ?: newerOf(row, all)
    return next?.let { heirOf(it, all) ?: it }
}

/** The PIN is lost, and the person has a newer store on this phone. */
internal fun isReplaced(row: PersonRow, all: List<PersonRow>): Boolean =
    Pins.isPinLocked(row) && heirOf(row, all) != null

/** True for an earlier store that may be this person's: the account is the same, or was lost with the server. */
internal fun mayBeEarlier(old: PersonRow, me: PersonRow, all: List<PersonRow>): Boolean = when {
    old.site != me.site || old.order >= me.order -> false
    old.heir.isNotEmpty() -> old.heir == me.id
    isSamePerson(old, me) -> newerOf(old, all)?.id == me.id
    else -> old.refused == LOST_DEVICE && newerOf(old, all) == null && old.id !in me.strangers
}

/** The server does not know the device any more: it was set up again from an older backup. */
internal const val LOST_DEVICE = "unknown_device"

/** What a store still holds. Records that are finished are there twice: to be read, and to be sent. */
internal class Holdings(val packages: List<PackageRow>, val records: Int, val drafts: Int, val changes: Int) {
    val isEmpty get() = packages.isEmpty() && records == 0 && changes == 0
}

internal suspend fun holdingsOf(vault: Vault): Holdings = vault.db.read { tx ->
    Holdings(
        packages = Tables.outbox.all(tx).filter { it.isUnsent },
        records = Tables.records.count(tx).toInt(),
        drafts = Tables.records.countBy(tx, "state", RecordState.DRAFT.key).toInt(),
        changes = Tables.changes.count(tx).toInt()
    )
}

/**
 * Does what several stores have to do together. One at a time; whatever is broken off goes on at the next call.
 *
 * A server that was set up again from an old backup may not know a device any more, and takes nothing from it. When
 * that person has joined again on this phone, the new store takes over what waits. A device that was revoked goes on
 * by itself: the server still takes its finished records.
 */
internal suspend fun rescue(rows: List<PersonRow>, vaultOf: suspend (person: String) -> Vault) {
    for (row in rows) {
        passOn(vaultOf(row.id)) { id -> if (rows.any { it.id == id }) vaultOf(id) else null }
    }
    for (old in rows) {
        val heir = heirOf(old, rows)
        if (heir?.wrapping == null || heir.refused.isNotEmpty()) continue
        val from = vaultOf(old.id)
        val to = vaultOf(heir.id)
        if (old.refused == LOST_DEVICE) adoptPackages(from, to)
        // Only a store that hears of forms can tell when this one comes back.
        if (old.wrapping == null) {
            holdingsOf(from).packages.filter { it.isLost }.forEach { movePackage(from, to, it) }
        }
    }
}
