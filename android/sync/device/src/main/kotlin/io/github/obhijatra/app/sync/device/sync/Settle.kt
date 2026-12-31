// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.phone.Writer
import io.github.obhijatra.app.sync.device.vault.E2EE
import io.github.obhijatra.app.sync.device.vault.Meta
import io.github.obhijatra.app.sync.device.vault.Outcome
import io.github.obhijatra.app.sync.device.vault.PackageBrief
import io.github.obhijatra.app.sync.device.vault.PackageRow
import io.github.obhijatra.app.sync.device.vault.PackageState
import io.github.obhijatra.app.sync.device.vault.RecordState
import io.github.obhijatra.app.sync.device.vault.Tables
import io.github.obhijatra.app.sync.device.vault.noteChanges

// What happens to a package and its record when the server has signed a receipt for it. Needs no key.

private const val DAY = 24 * 3_600_000L
internal const val UNKNOWN_FORM = "unknown_form"
internal const val NOT_ALLOWED = "not_allowed"

/** No refusal: the sealed bytes on this phone cannot be read any more. They can be made again from the answers. */
internal const val UNREADABLE = "damaged"

/** The reasons of a refusal that can pass by themselves: the form, or the person's role, may come back. */
internal fun mayPass(reason: String): Boolean = reason == UNKNOWN_FORM || reason == NOT_ALLOWED

/** True if the server will never take a package that needs a person for this reason. */
internal fun isFinal(reason: String): Boolean = !mayPass(reason) && reason != UNREADABLE

/** True for a package that goes on by itself when its form or the person's role comes back; see Reform.kt. */
internal val PackageRow.isLost: Boolean get() = isLost(state, reason)
internal val PackageBrief.isLost: Boolean get() = isLost(state, reason)

private fun isLost(state: PackageState, reason: String) = state == PackageState.ATTENTION && mayPass(reason)

/**
 * Acts on a trusted receipt. This is the only place where a package leaves the outbox because the server has it.
 * [outboxOnly] says that nobody can look after the package here any more.
 */
internal fun settlePackage(tx: Writer, id: String, outcome: Outcome, outboxOnly: Boolean) {
    // The record was packed again meanwhile; the new package will get its own receipt.
    val p = Tables.outbox.get(tx, id) ?: return
    if (outcome.status == "rejected") return refuse(tx, p, outcome.reason, outboxOnly)
    if (p.recordIn.isNotEmpty()) {
        return Tables.outbox.put(tx, p.copy(state = PackageState.DONE, reason = "", outcome = outcome))
    }
    Tables.outbox.delete(tx, id)
    val known = receive(tx, p, outcome)
    if (known && p.mode == E2EE) {
        Tables.kept.put(tx, p.copy(state = PackageState.DONE, reason = ""))
    } else {
        Tables.sealed.delete(tx, p.bytes)
    }
}

private fun refuse(tx: Writer, p: PackageRow, reason: String, outboxOnly: Boolean) {
    if (outboxOnly && p.recordIn.isEmpty() && isFinal(reason)) {
        Tables.outbox.delete(tx, p.id)
        Tables.sealed.delete(tx, p.bytes)
        return
    }
    Tables.outbox.put(tx, p.copy(state = PackageState.ATTENTION, reason = reason))
    if (isFinal(reason)) noteChanges(tx, p.record) { it.copy(refused = true) }
}

/** Notes on a record of this store that the server has it. False if the record is not here. */
private fun receive(tx: Writer, p: PackageRow, outcome: Outcome): Boolean {
    val receivedIn = (Meta.pull.get(tx)?.number ?: 0) + 1
    noteChanges(tx, p.record) { it.copy(receivedIn = receivedIn, refused = false) }
    val row = Tables.records.get(tx, p.record) ?: return false
    Tables.records.put(
        tx,
        row.copy(
            state = RecordState.SENT,
            sentAt = outcome.at,
            purgeAt = outcome.at + row.keepDays * DAY,
            status = outcome.status,
            reason = outcome.reason,
            sentBy = p.device,
            receivedIn = receivedIn,
            gone = false
        )
    )
    return true
}

/** The record of this package is on its way once more. */
internal fun sendsAgain(tx: Writer, p: PackageRow) {
    noteChanges(tx, p.record) { it.copy(receivedIn = 0, refused = false) }
    val row = Tables.records.get(tx, p.record) ?: return
    Tables.records.put(
        tx,
        row.copy(
            state = RecordState.FINAL,
            sentAt = 0,
            sentBy = "",
            purgeAt = 0,
            status = "",
            reason = "",
            receivedIn = 0,
            gone = false,
            form = p.form,
            version = p.version
        )
    )
}
