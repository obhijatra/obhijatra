// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.sync.device.phone.Reader
import io.github.obhijatra.app.sync.device.sync.ItemKind
import io.github.obhijatra.app.sync.device.sync.SubmissionItem
import io.github.obhijatra.app.sync.device.unlessDamaged

/**
 * A record as lists need it: how it is stored, and its heading, which can be read only while the store is open. Null
 * for one that cannot be read any more: it must not hide all the others.
 */
internal class KnownRecord(val row: RecordRow, val head: Head?)

/**
 * All records, and what the server says about them, decrypted once after the store was opened. Never the answers. It
 * never changes; [change] makes the next one.
 */
internal class OpenRecords private constructor(
    /** By their IDs; and by group, because records that corrected each other here tell about each other. */
    val records: Shelf<KnownRecord>,
    private val items: Shelf<SubmissionItem>,
    /** The IDs of items that cannot be read any more. */
    private val damaged: Set<String>
) {
    private constructor() : this(
        Shelf({ it.row.group }, compareBy { it.row.id }),
        Shelf({ it.instance }, compareBy { it.id }),
        emptySet()
    )

    /** False if something that the server says about records cannot be read any more. */
    val isWhole: Boolean get() = damaged.isEmpty()

    /** What the server says about a record. One that was corrected elsewhere is found by the ID it had before. */
    fun itemOf(row: RecordRow): SubmissionItem? = itemOf(row.instance) ?: items[row.item]

    fun itemOf(instance: String): SubmissionItem? = items.of(instance).lastOrNull()

    fun item(id: String): SubmissionItem? = items[id]

    private fun change(c: VaultContext, records: Map<String, RecordRow?>, items: Map<String, ObjectRow?>): OpenRecords {
        val rows = items.filterKeys { it.startsWith(SUBMISSION) }.mapKeys { it.key.removePrefix(SUBMISSION) }
        val read = rows.mapValues { (_, row) ->
            row?.let { unlessDamaged { c.openItem(ItemKind.SUBMISSION, it) } }
        }
        return OpenRecords(
            this.records.with(records.mapValues { (id, row) -> row?.let { known(c, it, this.records[id]) } }),
            this.items.with(read),
            damaged - rows.keys + rows.filter { (id, row) -> row != null && read[id] == null }.keys
        )
    }

    private fun known(c: VaultContext, row: RecordRow, before: KnownRecord?): KnownRecord {
        val same = before != null && before.row.box.contentEquals(row.box)
        return KnownRecord(row, if (same) before.head else unlessDamaged { c.openHead(row) })
    }

    /** The rows of a store that this is made from, still encrypted. */
    private class Rows(val records: List<RecordRow>, val items: List<ObjectRow>)

    companion object {
        private val SUBMISSION = "${ItemKind.SUBMISSION.name}|"

        fun of(c: VaultContext): LiveCopy<*, OpenRecords> = LiveCopy(
            c.db,
            setOf(Tables.records, Tables.objects),
            read = ::read,
            make = { rows ->
                OpenRecords().change(
                    c,
                    rows.records.associateBy { it.id },
                    rows.items.associateBy { Tables.objects.keyOf(it.kind, it.id) }
                )
            },
            change = { old, edits -> old.change(c, edits.of(Tables.records), edits.of(Tables.objects)) }
        )

        private fun read(tx: Reader) = Rows(Tables.records.all(tx), Tables.objects.all(tx, ItemKind.SUBMISSION.name))
    }
}

private const val RECORDS = "records"

internal fun VaultContext.openHead(row: RecordRow): Head = openJson(RECORDS, row.id, Head.serializer(), row.box)

internal fun VaultContext.lockHead(id: String, head: Head): ByteArray = lockJson(RECORDS, id, Head.serializer(), head)
