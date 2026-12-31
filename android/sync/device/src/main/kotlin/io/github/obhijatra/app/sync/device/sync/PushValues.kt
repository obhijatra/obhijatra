// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.vault.PackageRow
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

// What Push sends, and what comes of it.

/** Room for the names and brackets around packages in a request. */
internal const val PER_PACKAGE = 64

/** What a request says about one package; [content] goes with it if it is small enough. */
internal class Entry(val row: PackageRow, val content: String?) {
    val size get() = row.manifest.length + (content?.length ?: 0) + PER_PACKAGE

    fun json(): JsonObject = buildJsonObject {
        put("manifest", row.manifest)
        content?.let { put("content", it) }
    }
}

/** The size of so many bytes when they are written as text. */
internal fun textSize(bytes: Long) = (bytes * 4 + 2) / 3

/** The server has the answers, but not every file. */
internal val PackageRow.lacksOnlyFiles: Boolean
    get() = parts.first().run { have == size } && parts.any { it.have < it.size }

/** What is left to do after one run over the outbox. */
internal class PushOutcome(
    /** Records for which a receipt came: sent, or refused for good. */
    val settled: Int,
    /** A large file is waiting for its next small piece. */
    val trickling: Boolean,
    /** Corrections may go now that the records they correct have arrived. */
    val unblocked: Boolean,
    /** The server dealt with something, or nothing waits for it to. Otherwise this run says nothing about it. */
    val served: Boolean,
    /** The newest fault that concerned one package only. */
    val error: DeviceError?
)
