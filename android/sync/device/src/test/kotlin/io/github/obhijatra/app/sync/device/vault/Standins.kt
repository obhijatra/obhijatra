// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.core.crypto.sha256
import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.sync.device.sync.ClientInfo
import io.github.obhijatra.app.sync.device.sync.PackOptions
import io.github.obhijatra.app.sync.device.sync.finalise
import io.github.obhijatra.app.sync.device.sync.settlePackage

// What the sync does to the store, without a server. Finishing a record and taking a receipt are the real thing;
// only a pull is played here, as short as it can be, and has its own tests in the folder "sync".

/**
 * Finishes a draft as the app does. [but] names files that the answers do not refer to; [answers] are the finished
 * ones, if they are others than those of the draft.
 */
internal suspend fun Vault.finish(record: String, but: Set<String> = emptySet(), answers: Answers? = null): PackageRow {
    // Many tests only name their form. Nobody could have filled it in before it was downloaded.
    if (library.missingFiles().any { it.sha256 == sha256(DEFINITION) }) addLibraryFile(DEFINITION.utf8())
    val named = files.list(record).map { it.name } - but
    finalise(this, record, PackOptions(ClientInfo("0.1.0", "Android 10", "bn"), named, answers))
    return db.read { Tables.outbox.all(it) }.single { it.record == record }
}

/** The server has taken a package, or refused it, and its receipt has come. */
internal suspend fun Vault.received(p: PackageRow, status: String = "accepted", reason: String = "") =
    db.write { tx -> settlePackage(tx, p.id, Outcome(status, reason, phone.now()), outboxOnly = false) }

/** What a page of a pull brings. */
internal class Pulled(
    val rows: Map<String, List<PulledRow>> = emptyMap(),
    val goneRows: List<String> = emptyList(),
    val objects: List<Triple<String, String, String>> = emptyList(),
    val gone: List<Pair<String, String>> = emptyList()
)

/** One pull of one page, with everything that happens at its end. [whole] says that it is a complete state. */
internal suspend fun Vault.pull(page: Pulled = Pulled(), whole: Boolean = false) {
    val state = db.write { tx ->
        val now = Meta.pull.get(tx) ?: PullState()
        now.copy(number = now.number + 1, open = true).also { Meta.pull.put(tx, it) }
    }
    val generation = if (whole) state.generation + 1 else state.generation
    val blocks = rows.prepare(state.nextBlock, generation, page.rows, page.goneRows)
    val objects = page.objects.map { (kind, id, data) -> library.prepare(kind, id, generation, json(data)) }
    db.write { tx ->
        objects.forEach { Tables.objects.put(tx, it) }
        rows.put(tx, blocks)
        for ((kind, id) in page.gone) {
            Tables.objects.delete(tx, kind, id)
            if (kind == "list") rows.drop(tx, id)
        }
        if (whole) {
            rows.dropOlder(tx, generation)
            for (row in Tables.objects.all(tx)) {
                if (row.generation < generation) Tables.objects.delete(tx, row.kind, row.id)
            }
        }
        Meta.pull.put(
            tx,
            state.copy(
                generation = generation,
                whole = state.whole || whole,
                wholeIn = if (whole) state.number else state.wholeIn,
                open = false,
                nextBlock = blocks.next
            )
        )
    }
    records.noteReviews()
    rows.tidy()
    records.purge()
}
