// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code.LOCKED
import io.github.obhijatra.app.sync.device.DeviceError.Code.STORAGE_FULL
import io.github.obhijatra.app.sync.device.isCode
import io.github.obhijatra.app.sync.device.phone.Writer
import io.github.obhijatra.app.sync.device.vault.E2EE
import io.github.obhijatra.app.sync.device.vault.Meta
import io.github.obhijatra.app.sync.device.vault.PackageRow
import io.github.obhijatra.app.sync.device.vault.PackageState
import io.github.obhijatra.app.sync.device.vault.RecordState
import io.github.obhijatra.app.sync.device.vault.Report
import io.github.obhijatra.app.sync.device.vault.Tables
import io.github.obhijatra.app.sync.device.vault.Topic
import io.github.obhijatra.app.sync.device.vault.Vault
import io.github.obhijatra.app.sync.device.vault.WipeState

// Orders from the administrators (contracts/osp-v1.md, section 6). They are on every page of a pull until this
// device has reported on them, so none has to be stored. Each is carried out once.

internal class Order(val id: String, val data: CommandItem)

/** How many carried-out commands are remembered. */
private const val REMEMBERED = 200

/**
 * Carries out the orders of a signed page. One that needs the open store waits, without a report, until the person
 * unlocks it.
 */
internal suspend fun obey(vault: Vault, orders: List<Order>, client: ClientInfo) {
    for (order in outstanding(vault, orders)) {
        when (order.data.type) {
            "wipe" -> Unit // see noteWipe()

            "lock" -> {
                // Noted first: whoever unlocks the app must not find it locked again by the same order.
                note(vault, Report(order.id, "done"))
                vault.lock()
            }

            "resend" -> resend(vault, order.data.since, client)?.let { note(vault, Report(order.id, it)) }

            else -> note(vault, Report(order.id, "unknown"))
        }
    }
}

/** The orders that have not been carried out yet. For others the report was lost: it goes once more. */
private suspend fun outstanding(vault: Vault, orders: List<Order>): List<Order> {
    if (orders.isEmpty()) return orders
    return vault.db.write { tx ->
        val done = Meta.commands.get(tx).orEmpty().associateBy { it.id }
        val reports = Meta.reports.get(tx).orEmpty()
        val lost = orders.mapNotNull { done[it.id] }.filter { report -> reports.none { it.id == report.id } }
        if (lost.isNotEmpty()) Meta.reports.put(tx, reports + lost)
        orders.filter { it.id !in done }
    }
}

/**
 * Lets every record go again that was finished after a time and is still here: the same package where it is,
 * otherwise a new one. The server recognises what it has. Returns the result to report, or null when some records
 * can only be packed once the store is open.
 */
private suspend fun resend(vault: Vault, since: Long, client: ClientInfo): String? {
    val (outbox, kept, records) = vault.db.read { tx ->
        val sent = Tables.records.by(tx, "state", RecordState.SENT.key)
        Triple(Tables.outbox.all(tx), Tables.kept.all(tx).associateBy { it.record }, sent)
    }
    val waiting = outbox.map { it.record }.toSet()
    val sent = records.filter { it.finalAt > since && it.id !in waiting }.sortedBy { it.finalAt }
    if (!vault.unlocked.value && sent.any { it.mode != E2EE && it.id !in kept }) return null
    var result = "done"
    outbox.filter { it.createdAt > since }.forEach { sendSame(vault, it) }
    for (row in sent) {
        val p = kept[row.id]
        try {
            when {
                p != null -> sendSame(vault, p)

                // Sealed again it would be another record, which the server could not compare.
                row.mode == E2EE -> result = "failed"

                else -> packAgain(vault, row.id, PackOptions(client))
            }
        } catch (e: DeviceError) {
            // Without the key or the space this must be tried again; other faults will not go away.
            if (e.isCode(LOCKED, STORAGE_FULL)) throw e
            result = "failed"
        }
    }
    vault.changed(Topic.RECORDS, Topic.OUTBOX)
    return result
}

/** Lets sealed files that are still here go at the next chance, under the manifest they have. */
private suspend fun sendSame(vault: Vault, p: PackageRow) {
    if (p.state == PackageState.DONE && p.recordIn.isNotEmpty()) return
    val me = vault.personRow()
    if (p.device != me.device) {
        // Only the device that signed a manifest can send it, and a store that was wiped cannot sign another.
        if (me.recordKey != null) packAnew(vault, p)
        return
    }
    vault.db.write { tx ->
        val row = Tables.outbox.get(tx, p.id) ?: Tables.kept.get(tx, p.id) ?: return@write
        Tables.kept.delete(tx, p.id)
        Tables.outbox.put(tx, row.afresh())
        sendsAgain(tx, row)
    }
}

/** Makes a package go at the next chance, whatever happened to it before. */
private fun PackageRow.afresh() =
    copy(state = PackageState.WAITING, reason = "", auto = true, attempts = 0, nextAt = 0, outcome = null)

/** Remembers the result of an order, for the server and for this phone. */
private suspend fun note(vault: Vault, report: Report) = vault.db.write { note(it, report) }

private fun note(tx: Writer, report: Report) {
    fun add(all: List<Report>?) = all.orEmpty().filter { it.id != report.id } + report
    Meta.commands.put(tx, add(Meta.commands.get(tx)).takeLast(REMEMBERED))
    Meta.reports.put(tx, add(Meta.reports.get(tx)))
}

/**
 * Remembers an order to wipe before anything else is done with the page that brought it: if the app dies now, the
 * wipe goes on at the next start. True if there is one.
 */
internal suspend fun noteWipe(vault: Vault, orders: List<Order>): Boolean {
    val order = outstanding(vault, orders).find { it.data.type == "wipe" } ?: return false
    val records = if (order.data.records == DROP) DROP else "send"
    vault.db.write { Meta.wipe.put(it, WipeState(order.id, records)) }
    return true
}

private const val DROP = "drop"

/**
 * Carries out an order to wipe, if one has come. Everything on this phone that belongs to this person becomes
 * unreadable and is then deleted. Finished records stay, if the order says so: nobody can read them here, and they
 * go on being sent. This may be broken off at any point and is then done again.
 */
internal suspend fun wipeIfOrdered(vault: Vault): Boolean {
    val order = vault.db.read { Meta.wipe.get(it) } ?: return false
    strip(vault, order)
    return true
}

/** Everything in a store but the outbox and what it needs. */
private val contents = with(Tables) {
    listOf(settings, objects, versions, changes, blocks, files, records, bodies).map { table -> table::clear } +
        listOf(blockIndexes, blockBodies, chunks).map { pieces -> pieces::clear }
}

/**
 * Leaves only the outbox, and what is needed to hand it in: the address and the keys of the server, and the key for
 * requests.
 */
internal suspend fun strip(vault: Vault, order: WipeState? = null) {
    // Without the keys, nothing that was encrypted can ever be opened again.
    vault.forgetKeys()
    vault.library.trust.forget()
    vault.db.write { tx ->
        contents.forEach { clear -> clear(tx) }
        for (p in Tables.kept.all(tx)) Tables.sealed.delete(tx, p.bytes)
        Tables.kept.clear(tx)
        for (p in Tables.outbox.all(tx)) {
            // The server refused this one for good, and there is nobody left who could change it.
            val lost = p.state == PackageState.ATTENTION && isFinal(p.reason) && p.recordIn.isEmpty()
            if (lost || order?.records == DROP) {
                Tables.outbox.delete(tx, p.id)
                Tables.sealed.delete(tx, p.bytes)
            } else if (p.state == PackageState.WAITING) {
                Tables.outbox.put(tx, p.afresh())
            }
        }
        keepOnly(tx, Meta.commands, Meta.reports, Meta.rules, Meta.wifiOnly)
        if (order != null) note(tx, Report(order.command, "done"))
    }
    vault.changed(*Topic.entries.toTypedArray())
}

/** Forgets every value of the store but these. */
private fun keepOnly(tx: Writer, vararg values: Meta<*>) {
    val back = values.map { it.held(tx) }
    Meta.clear(tx)
    back.forEach { it() }
}

private fun <T> Meta<T>.held(tx: Writer): () -> Unit = get(tx).let { value -> { if (value != null) put(tx, value) } }
