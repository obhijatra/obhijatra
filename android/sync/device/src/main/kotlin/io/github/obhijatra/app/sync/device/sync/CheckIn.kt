// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.vault.Meta
import io.github.obhijatra.app.sync.device.vault.RecordState
import io.github.obhijatra.app.sync.device.vault.Tables
import io.github.obhijatra.app.sync.device.vault.Vault
import io.github.obhijatra.app.sync.device.vault.isUnsent
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import kotlinx.serialization.json.putJsonArray

/** The most results of commands that one check-in may carry. */
private const val MOST_REPORTS = 100

/**
 * Tells the administrators how this phone is doing: how much is still unsent, and which commands have been carried
 * out. Works while the store is locked.
 */
internal suspend fun checkIn(vault: Vault, client: Client, about: ClientInfo) {
    val (unsent, drafts, reports) = vault.db.read { tx ->
        Triple(
            Tables.outbox.all(tx).filter { it.isUnsent },
            Tables.records.countBy(tx, "state", RecordState.DRAFT.key),
            Meta.reports.get(tx).orEmpty().take(MOST_REPORTS)
        )
    }
    val news = buildJsonObject {
        put("app", about.version)
        put("os", about.os)
        put("unsent", unsent.size)
        unsent.minOfOrNull { it.createdAt }?.let { put("oldest_unsent", it) }
        put("drafts", drafts)
        put("free_bytes", vault.phone.freeSpace())
        putJsonArray("commands") {
            for ((id, result) in reports) {
                add(
                    buildJsonObject {
                        put("id", id)
                        put("result", result)
                    }
                )
            }
        }
    }
    client.send(Request("POST", "/osp/v1/checkin", jsonBody(news))) {}
    val told = reports.map { it.id }.toSet()
    vault.db.write { tx ->
        Meta.reports.put(tx, Meta.reports.get(tx).orEmpty().filter { it.id !in told })
        Meta.lastCheckIn.put(tx, vault.phone.now())
    }
}
