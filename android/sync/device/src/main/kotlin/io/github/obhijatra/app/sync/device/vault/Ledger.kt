// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.sync.device.RecordProgress
import io.github.obhijatra.app.sync.device.phone.Reader
import io.github.obhijatra.app.sync.device.sync.Cargo
import io.github.obhijatra.app.sync.device.sync.cargoOf

/**
 * What is kept in memory of a [PackageRow]. The manifest is not in it, so nobody can take this for the package and
 * send it, or store it again.
 */
internal data class PackageBrief(
    val id: String,
    val seq: Long,
    val record: String,
    val recordIn: String,
    val instance: String,
    val replaces: String,
    val bytes: String,
    val state: PackageState,
    val reason: String,
    val auto: Boolean,
    val inDoubt: Boolean,
    val attempts: Int,
    val nextAt: Long,
    val createdAt: Long,
    /** Bytes that the server has, and bytes in all. */
    val have: Long,
    val size: Long,
    /** One of its files is a large one, and the server does not have it yet. */
    val hasLargeFile: Boolean
) {
    constructor(p: PackageRow) : this(
        id = p.id,
        seq = p.seq,
        record = p.record,
        recordIn = p.recordIn,
        instance = p.instance,
        replaces = p.replaces,
        // Nearly always the same, and then one text is enough for both.
        bytes = if (p.bytes == p.id) p.id else p.bytes,
        state = p.state,
        reason = p.reason,
        auto = p.auto,
        inDoubt = p.inDoubt,
        attempts = p.attempts,
        nextAt = p.nextAt,
        createdAt = p.createdAt,
        have = p.parts.sumOf { it.have },
        size = p.parts.sumOf { it.size },
        // The first part is the answers, which never wait for another network.
        hasLargeFile = p.parts.drop(1).any { it.have < it.size && cargoOf(it.size) == Cargo.LARGE_FILE }
    )

    /** The record is finished and the server does not have it yet; one that needs a person is among them. */
    val isUnsent: Boolean get() = state != PackageState.DONE

    /** It counts in the store that holds the record, unless a person has to decide about it here. */
    val counts: Boolean get() = isUnsent && (recordIn.isEmpty() || state == PackageState.ATTENTION)

    /** How the record is getting on, apart from what is on its way at this moment. */
    val progress: RecordProgress
        get() = RecordProgress(
            state = when (state) {
                PackageState.ATTENTION -> RecordProgress.State.ATTENTION
                else -> RecordProgress.State.WAITING
            },
            sent = have,
            size = size,
            reason = reason,
            nextAt = nextAt,
            byHand = !auto,
            hasLargeFile = hasLargeFile
        )
}

/** The review state in which a person has something to correct. */
private const val TO_CORRECT = "has_issues"

/** When the copy of a record is deleted here. Null for one that stays: not sent yet, or to be corrected. */
internal val RecordRow.goesAt: Long?
    get() = purgeAt.takeIf { state == RecordState.SENT && review != TO_CORRECT }

/** What is kept in memory of a record while the store is locked. */
private class RecordBrief(row: RecordRow) {
    val state = row.state
    val goesAt = row.goesAt
}

/**
 * How sending stands: every package in the outbox, how it is with every record, and what follows from them. Nothing in
 * it needs the PIN, so it is known while the store is locked as well. It never changes; [with] makes the next one from
 * what has changed.
 */
internal class Ledger private constructor(
    /** By their IDs, and by record. */
    val packages: Shelf<PackageBrief>,
    private val records: Snapshot<RecordBrief>,
    /** By record, for each that is unsent. */
    val progress: Snapshot<RecordProgress>,
    /** How many finished records the server does not have yet, those that need a person included. */
    val unsent: Int,
    /** How many packages need a person. */
    val attention: Int,
    val drafts: Int
) {
    private constructor() : this(Shelf(PackageBrief::record, compareBy { it.id }), Snapshot(), Snapshot(), 0, 0, 0)

    /** The records whose copies here are to be deleted by now. */
    fun due(now: Long): List<String> =
        records.entries.filter { (_, record) -> record.goesAt != null && record.goesAt <= now }.map { it.key }

    fun with(edits: Edits): Ledger = with(
        edits.of(Tables.outbox).mapValues { (_, row) -> row?.let(::PackageBrief) },
        edits.of(Tables.records).mapValues { (_, row) -> row?.let(::RecordBrief) }
    )

    private fun with(freshPackages: Map<String, PackageBrief?>, freshRecords: Map<String, RecordBrief?>): Ledger {
        val nextPackages = packages.with(freshPackages)
        val nextRecords = records.with(freshRecords)
        val old = freshPackages.keys.mapNotNull { packages[it] }
        val new = freshPackages.values.filterNotNull()
        val touched = freshRecords.keys + old.map { it.record } + new.map { it.record }
        return Ledger(
            nextPackages,
            nextRecords,
            progress.with(touched.associateWith { nextPackages.of(it).lastOrNull { p -> p.isUnsent }?.progress }),
            unsent + touched.count { isUnsent(it, nextPackages, nextRecords) } -
                touched.count { isUnsent(it, packages, records) },
            attention + new.count { it.state == PackageState.ATTENTION } -
                old.count { it.state == PackageState.ATTENTION },
            drafts + freshRecords.values.count { it?.state == RecordState.DRAFT } -
                freshRecords.keys.count { records[it]?.state == RecordState.DRAFT }
        )
    }

    private fun isUnsent(record: String, packages: Shelf<PackageBrief>, records: Snapshot<RecordBrief>) =
        records[record]?.state == RecordState.FINAL || packages.of(record).any { it.counts }

    /** The rows of a store that this is made from. */
    private class Rows(val packages: Map<String, PackageBrief>, val records: Map<String, RecordBrief>)

    companion object {
        /** Keeps a ledger of this store, from the first time that somebody asks for it. */
        fun of(store: Store): LiveCopy<*, Ledger> = LiveCopy(
            store,
            setOf(Tables.outbox, Tables.records),
            read = ::read,
            make = { Ledger().with(it.packages, it.records) },
            change = Ledger::with
        )

        private fun read(tx: Reader): Rows {
            val packages = HashMap<String, PackageBrief>()
            Tables.outbox.each(tx) { packages[it.id] = PackageBrief(it) }
            val records = HashMap<String, RecordBrief>()
            Tables.records.each(tx) { records[it.id] = RecordBrief(it) }
            return Rows(packages, records)
        }
    }
}
