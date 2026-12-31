// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.uuid
import io.github.obhijatra.app.sync.device.each
import io.github.obhijatra.app.sync.device.ifRoom
import io.github.obhijatra.app.sync.device.vault.Outbox
import io.github.obhijatra.app.sync.device.vault.Outcome
import io.github.obhijatra.app.sync.device.vault.PackageRow
import io.github.obhijatra.app.sync.device.vault.PackageState
import io.github.obhijatra.app.sync.device.vault.PersonRow
import io.github.obhijatra.app.sync.device.vault.Tables
import io.github.obhijatra.app.sync.device.vault.Topic
import io.github.obhijatra.app.sync.device.vault.Vault

// A person who has to connect again gets a new device ID and a new store, and what the earlier one holds goes along
// (contracts/osp-v1.md, section 2). This is about sealed records: they move without a PIN, because nobody has to open
// them. The rest is in Move.kt.
//
// A record and its package need not be in the same store. As long as the server knows the old device, that one hands
// its packages in itself, while their records may have moved; and packages can move before the person has given the old
// PIN. PackageRow.recordIn then names the store to which the record went, and passOn() tells the one that holds it now
// what became of the package.
//
// Every step may be broken off at any point and done again: something is written where it goes before it is deleted
// where it was, and what is there already is not written twice.

/**
 * Moves packages that wait into a later store, for a server that does not know the old device any more. The sealed
 * bytes stay as they are; only a new manifest is signed, by the new device. This needs neither the old PIN nor the
 * old device's rights. Throws at the end if one of them could not move.
 */
internal suspend fun adoptPackages(from: Vault, to: Vault) {
    // One that was refused needs a person, unless it can go on by itself.
    val packages =
        from.packages(from.ledger().packages.values.filter { it.state == PackageState.WAITING || it.isLost })
    if (packages.isEmpty()) return
    val fault = to.writing.write { each(packages) { adoptPackage(from, to, it) } }
    from.changed(Topic.RECORDS, Topic.OUTBOX)
    to.changed(Topic.RECORDS, Topic.OUTBOX)
    fault?.let { throw it }
}

private suspend fun adoptPackage(from: Vault, to: Vault, old: PackageRow) {
    if (!hasBytes(to, old.bytes)) {
        copySealed(from, to, old.bytes)
        val new = old.copy(
            id = uuid(),
            parts = old.parts.map { it.copy(have = 0) },
            recordIn = whereRecordIs(from, to, old)
        )
        to.alone(CHAIN) {
            val p = link(to, new)
            to.db.write { tx ->
                Outbox.advanceChain(tx, p.before, p.row)
                Tables.outbox.put(tx, p.row)
            }
        }
    }
    dropPackage(from, old)
}

/** Moves a package as it is, under the manifest it has, for the store that looks after it from now on. */
internal suspend fun movePackage(from: Vault, to: Vault, p: PackageRow) {
    to.writing.write {
        if (!hasBytes(to, p.bytes)) {
            copySealed(from, to, p.bytes)
            val recordIn = whereRecordIs(from, to, p)
            to.db.write { Tables.outbox.put(it, p.copy(recordIn = recordIn)) }
        }
    }
    dropPackage(from, p)
}

/** The value of recordIn once the package has moved. */
private suspend fun whereRecordIs(from: Vault, to: Vault, p: PackageRow): String = when {
    p.recordIn == to.person -> ""
    p.recordIn.isNotEmpty() -> p.recordIn
    else -> if (from.records.row(p.record) != null) from.person else ""
}

internal suspend fun hasBytes(vault: Vault, bytes: String): Boolean =
    vault.ledger().packages.values.any { it.bytes == bytes }

/** Piece by piece: together they may be too much for the memory. */
internal suspend fun copySealed(from: Vault, to: Vault, name: String) {
    for ((part, piece) in from.db.read { Tables.sealed.of(it, name) }) {
        val box = from.db.read { Tables.sealed.get(it, name, part, piece) } ?: continue
        to.db.write { Tables.sealed.put(it, name, part, piece, box = box) }
    }
}

private suspend fun dropPackage(from: Vault, p: PackageRow) = from.db.write { tx ->
    Tables.outbox.delete(tx, p.id)
    Tables.sealed.delete(tx, p.bytes)
}

/**
 * Tells other stores what became of packages whose records they hold. [rows] are all the stores of this phone. Throws
 * at the end if one of them could not be told.
 */
internal suspend fun passOn(from: Vault, rows: List<PersonRow>, vaultOf: suspend (person: String) -> Vault) {
    val settled = from.packages(
        from.ledger().packages.values.filter { it.recordIn.isNotEmpty() && it.state != PackageState.WAITING }
    )
    if (settled.isEmpty()) return
    val outboxOnly = from.personRow().wrapping == null
    each(settled) { p ->
        val holder = holderOf(p.record, rows, vaultOf).takeIf { it !== from }
        // One that was refused goes to its record only when nobody is left here to look after it.
        if (p.state == PackageState.ATTENTION && !outboxOnly && holder != null) return@each
        val outcome = p.outcome ?: Outcome("rejected", p.reason, at = 0)
        if (holder != null) {
            holder.writing.write {
                copySealed(from, holder, p.bytes)
                settleIn(holder, p, outcome, outboxOnly = false)
            }
            dropPackage(from, p)
            holder.changed(Topic.RECORDS, Topic.ROWS)
            ifRoom { holder.records.purge() }
        } else {
            settleIn(from, p, outcome, outboxOnly)
        }
        from.changed(Topic.RECORDS)
    }?.let { throw it }
}

/**
 * The store that holds a record. It need not be the one to which the record went first: the person may have joined once
 * more since. The newest counts, as a record that is just moving is in two.
 */
private suspend fun holderOf(
    record: String,
    rows: List<PersonRow>,
    vaultOf: suspend (person: String) -> Vault
): Vault? = rows.sortedByDescending { it.order }.firstNotNullOfOrNull { row ->
    vaultOf(row.id).takeIf { it.records.row(record) != null }
}

private suspend fun settleIn(vault: Vault, p: PackageRow, outcome: Outcome, outboxOnly: Boolean) =
    vault.db.write { tx ->
        Tables.outbox.put(tx, p.copy(recordIn = ""))
        settlePackage(tx, p.id, outcome, outboxOnly)
    }
