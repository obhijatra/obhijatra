// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code.LOCKED
import io.github.obhijatra.app.sync.device.DeviceError.Code.STORAGE_FULL
import io.github.obhijatra.app.sync.device.each
import io.github.obhijatra.app.sync.device.ifRoom
import io.github.obhijatra.app.sync.device.isCode
import io.github.obhijatra.app.sync.device.phone.Writer
import io.github.obhijatra.app.sync.device.vault.E2EE
import io.github.obhijatra.app.sync.device.vault.Meta
import io.github.obhijatra.app.sync.device.vault.PackageRow
import io.github.obhijatra.app.sync.device.vault.PackageState
import io.github.obhijatra.app.sync.device.vault.RecordRow
import io.github.obhijatra.app.sync.device.vault.RecordState
import io.github.obhijatra.app.sync.device.vault.Report
import io.github.obhijatra.app.sync.device.vault.Resending
import io.github.obhijatra.app.sync.device.vault.Tables
import io.github.obhijatra.app.sync.device.vault.Topic
import io.github.obhijatra.app.sync.device.vault.Vault
import io.github.obhijatra.app.sync.device.vault.WipeState

// Orders from the administrators (contracts/osp-v1.md, section 6). They are on every page of a pull until this
// device has reported on them, so none has to be stored. Each is carried out once.

internal class Order(
    val id: String,
    val data: CommandItem,
    /** How far this phone's clock was ahead of the server's when the order came, in milliseconds. */
    val ahead: Long
)

/** How many carried-out commands are remembered. */
private const val REMEMBERED = 200

/**
 * Carries out the orders of a signed page. One that needs the open store waits, without a report, until the person
 * unlocks it. Throws at the end if there was no room for one; it is tried again.
 */
internal suspend fun obey(vault: Vault, orders: List<Order>, client: ClientInfo) {
    each(outstanding(vault, orders)) { carryOut(vault, it, client) }?.let { throw it }
}

private suspend fun carryOut(vault: Vault, order: Order, client: ClientInfo) {
    when (order.data.type) {
        "wipe" -> Unit // see noteWipe()

        "lock" -> {
            // Noted first: whoever unlocks the app must not find it locked again by the same order.
            ifRoom { note(vault, Report(order.id, "done")) }
            vault.lock()
        }

        "resend" -> resend(vault, order, client)?.let { note(vault, Report(order.id, it)) }

        else -> note(vault, Report(order.id, "unknown"))
    }
}

/** The orders that have not been carried out yet. For others the report was lost: it goes once more. */
private suspend fun outstanding(vault: Vault, orders: List<Order>): List<Order> {
    if (orders.isEmpty()) return orders
    val done = vault.db.read { Meta.commands.get(it) }.orEmpty().associateBy { it.id }
    // Without room for that, the server names them again. What it orders now may not wait for it.
    ifRoom {
        vault.db.write { tx ->
            val reports = Meta.reports.get(tx).orEmpty()
            val lost = orders.mapNotNull { done[it.id] }.filter { report -> reports.none { it.id == report.id } }
            if (lost.isNotEmpty()) Meta.reports.put(tx, reports + lost)
        }
    }
    return orders.filter { it.id !in done }
}

/**
 * Lets every record go again that was finished after a time and is still here: the same package where it is,
 * otherwise a new one. The server recognises what it has. Returns the result to report, or null when some records
 * can only be packed once the store is open. Throws STORAGE_FULL at the end if there was no room for some: the others
 * go, and once they are sent there may be.
 */
private suspend fun resend(vault: Vault, order: Order, client: ClientInfo): String? {
    val (outbox, kept, records) = vault.db.read { tx ->
        val sent = Tables.records.by(tx, "state", RecordState.SENT.key)
        Triple(Tables.outbox.all(tx), Tables.kept.all(tx).associateBy { it.record }, sent)
    }
    val isAskedFor = askedFor(vault, order)
    val waiting = outbox.map { it.record }.toSet()
    val sent = records.filter { isAskedFor(it.finalAt) && it.id !in waiting }.sortedBy { it.finalAt }
    if (!vault.unlocked.value && sent.any { it.mode != E2EE && it.id !in kept }) return null
    var result = "done"
    val now = vault.phone.now()
    val begun = vault.db.read { Meta.resending.get(it) }?.takeIf { it.command == order.id }?.at
    if (begun == null) {
        // Only now: one that is refused again would otherwise go in every round until there is room for the rest.
        each(outbox.filter { isAskedFor(it.createdAt) }) { if (!sendSame(vault, it)) result = "failed" }
            ?.let { throw it }
        ifRoom { vault.db.write { Meta.resending.put(it, Resending(order.id, now)) } }
    }
    // What was sent since the order was begun has gone once more.
    val left = if (begun == null) sent else sent.filter { it.sentAt !in begun..now }
    val full = each(left) { if (!sendOnceMore(vault, it, kept[it.id], client)) result = "failed" }
    vault.changed(Topic.RECORDS, Topic.OUTBOX)
    full?.let { throw it }
    return result
}

/**
 * Tells whether something was finished after the time that an order names. That is a time of the server, and this
 * phone's clock may be wrong, or may have been when the record was finished. Whatever is in doubt was, also what
 * comes from an earlier enrolment: the server recognises what it has.
 */
private suspend fun askedFor(vault: Vault, order: Order): (at: Long) -> Boolean {
    val since = order.data.since
    val now = vault.phone.now()
    val joined = vault.personRow().createdAt
    return { at -> at > since || at - order.ahead > since || at > now || at < joined }
}

/**
 * Lets a sent record go again, with the sealed files that are still here if there are any. False if that cannot be
 * done. Throws LOCKED or STORAGE_FULL when it may be possible later.
 */
internal suspend fun sendOnceMore(vault: Vault, record: RecordRow, kept: PackageRow?, client: ClientInfo): Boolean =
    try {
        when {
            kept != null -> sendSame(vault, kept)

            // Sealed again it would be another record, which the server could not compare.
            record.mode == E2EE -> false

            else -> {
                packAgain(vault, record.id, PackOptions(client))
                true
            }
        }
    } catch (e: DeviceError) {
        if (e.isCode(LOCKED, STORAGE_FULL)) throw e
        false
    }

/**
 * Lets sealed files that are still here go at the next chance, under the manifest they have. False if nobody can sign
 * the new one that they need.
 */
private suspend fun sendSame(vault: Vault, p: PackageRow): Boolean {
    if (p.state == PackageState.DONE && p.recordIn.isNotEmpty()) return true
    val me = vault.personRow()
    if (p.device != me.device) {
        // Only the device that signed a manifest can send it, and a store that was wiped cannot sign another.
        if (me.recordKey != null) packAnew(vault, p)
        return me.recordKey != null
    }
    vault.db.write { tx ->
        val row = Tables.outbox.get(tx, p.id) ?: Tables.kept.get(tx, p.id) ?: return@write
        Tables.kept.delete(tx, p.id)
        // The server may have lost the answers, too. Those do not wait until a file can go.
        Tables.outbox.put(tx, row.afresh().copy(inDoubt = true))
        sendsAgain(tx, row)
    }
    return true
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
 * wipe goes on at the next start. Without room for that it is carried out at once: the order comes again until it is
 * reported. True if there is one.
 */
internal suspend fun noteWipe(vault: Vault, orders: List<Order>): Boolean {
    val order = outstanding(vault, orders).find { it.data.type == "wipe" } ?: return false
    val wipe = WipeState(order.id, if (order.data.records == DROP) DROP else "send")
    try {
        vault.db.write { Meta.wipe.put(it, wipe) }
    } catch (e: DeviceError) {
        if (!e.isCode(STORAGE_FULL)) throw e
        strip(vault, wipe)
    }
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
    makingRoom(vault, order) { vault.forgetKeys() }
    vault.library.trust.forget()
    makingRoom(vault, order) {
        vault.db.write { tx ->
            empty(tx, order)
            for (p in Tables.outbox.all(tx)) if (p.state == PackageState.WAITING) Tables.outbox.put(tx, p.afresh())
            keepOnly(tx, Meta.commands, Meta.reports, Meta.rules, Meta.wifiOnly)
            if (order != null) note(tx, Report(order.command, "done"))
        }
    }
    vault.changed(*Topic.entries.toTypedArray())
}

/** Does one step of [strip]. Without room for it, what has to go in any case goes first. */
private suspend fun makingRoom(vault: Vault, order: WipeState?, step: suspend () -> Unit) {
    try {
        step()
    } catch (e: DeviceError) {
        if (!e.isCode(STORAGE_FULL)) throw e
        // On a disk without any room even deleting can fail. This does not need any.
        if (order != null) vault.destroyKeys()
        vault.db.write { empty(it, order) }
        step()
    }
}

/** Deletes everything that [strip] does not leave, and writes nothing. */
private fun empty(tx: Writer, order: WipeState?) {
    contents.forEach { clear -> clear(tx) }
    for (p in Tables.kept.all(tx)) Tables.sealed.delete(tx, p.bytes)
    Tables.kept.clear(tx)
    for (p in Tables.outbox.all(tx)) {
        // The server refused this one for good, and there is nobody left who could change it.
        val lost = p.state == PackageState.ATTENTION && isFinal(p.reason) && p.recordIn.isEmpty()
        if (!lost && order?.records != DROP) continue
        Tables.outbox.delete(tx, p.id)
        Tables.sealed.delete(tx, p.bytes)
    }
}

/** Forgets every value of the store but these. */
private fun keepOnly(tx: Writer, vararg values: Meta<*>) {
    val back = values.map { it.held(tx) }
    Meta.clear(tx)
    back.forEach { it() }
}

private fun <T> Meta<T>.held(tx: Writer): () -> Unit = get(tx).let { value -> { if (value != null) put(tx, value) } }
