// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.RecordProgress
import io.github.obhijatra.app.sync.device.phone.Reader
import io.github.obhijatra.app.sync.device.vault.Ledger
import io.github.obhijatra.app.sync.device.vault.PackageBrief
import io.github.obhijatra.app.sync.device.vault.PackageState
import io.github.obhijatra.app.sync.device.vault.RecordState
import io.github.obhijatra.app.sync.device.vault.Tables
import org.junit.Assert.assertEquals

/** How sending stands, counted from all rows, as simply as it can be. */
private data class Counted(
    val packages: Set<PackageBrief>,
    val progress: Map<String, RecordProgress>,
    val unsent: Int,
    val attention: Int,
    val drafts: Int,
    val due: Set<String>
) {
    constructor(ledger: Ledger, at: Long) : this(
        ledger.packages.values.toSet(),
        ledger.progress,
        ledger.unsent,
        ledger.attention,
        ledger.drafts,
        ledger.due(at).toSet()
    )
}

private fun count(tx: Reader, at: Long): Counted {
    val packages = Tables.outbox.all(tx)
    val outbox = packages.filter { it.state != PackageState.DONE }
    val records = Tables.records.all(tx)
    val finished = records.filter { it.state == RecordState.FINAL }.map { it.id }
    val counted = outbox.filter { it.recordIn.isEmpty() || it.state == PackageState.ATTENTION }.map { it.record }
    return Counted(
        packages = packages.map(::PackageBrief).toSet(),
        progress = outbox.associate { p ->
            val needsPerson = p.state == PackageState.ATTENTION
            val state = if (needsPerson) RecordProgress.State.ATTENTION else RecordProgress.State.WAITING
            val (sent, size) = p.parts.sumOf { it.have } to p.parts.sumOf { it.size }
            // The answers come first, and never wait for another network.
            val large = p.parts.drop(1).any { it.have < it.size && it.size > 1 shl 20 }
            p.record to RecordProgress(state, sent, size, p.reason, p.nextAt, byHand = !p.auto, hasLargeFile = large)
        },
        unsent = (finished + counted).toSet().size,
        attention = outbox.count { it.state == PackageState.ATTENTION },
        drafts = records.count { it.state == RecordState.DRAFT },
        due = records.filter { it.state == RecordState.SENT && it.purgeAt <= at && it.review != "has_issues" }
            .map { it.id }.toSet()
    )
}

/** What is known of the outbox says the same as the files, whether the store is open or not. */
internal suspend fun Field.assertLedgerInStep(message: String) = undisturbed {
    val at = phone.now()
    val stored = look(person) { count(it, at) }
    assertEquals(message, stored, Counted(vault.ledger(), at))
}

/** Everything that screens can ask an open store about its records and lists. */
private suspend fun Field.shown(lists: List<String>): List<Any?> = listOf(
    records(),
    vault.changes.all().map { (row, change) ->
        change to row.run { listOf(record, n, seq, group, instance, item, receivedIn, refused) }
    }
) + lists.map { list ->
    val view = vault.rows.list(list)
    listOf(view.size, view.uuids(), view.uuids().map { view.get(it) }, view.find("a"))
}

/** Reads everything again. It must say the same as what was changed step by step until now. */
internal suspend fun Field.assertSameWhenReadAgain(message: String, vararg lists: String) = undisturbed {
    // What the phone is storing at this moment would be a difference between the two looks.
    quiet()
    val before = shown(lists.toList())
    vault.trim()
    assertEquals(message, shown(lists.toList()), before)
    for (record in records()) assertEquals(message, record, vault.records.open(record.id).summary)
}

/** The state that screens show has the same numbers, once it has caught up. */
internal suspend fun Field.assertStateInStep(message: String) {
    pass(MINUTES)
    val stored = look(person) { count(it, phone.now()) }
    assertEquals(message, stored.progress, state.progress)
    val numbers = stored.run { listOf(unsent, attention, drafts) }
    assertEquals(message, numbers, state.run { listOf(unsent, attention, drafts) })
}

/** While this looks, the app does not die, and the disk is not full. */
private suspend fun Field.undisturbed(look: suspend () -> Unit) {
    val (killer, full) = killer to isDiskFull
    this.killer = { false }
    isDiskFull = { false }
    try {
        look()
    } finally {
        this.killer = killer
        isDiskFull = full
    }
}
