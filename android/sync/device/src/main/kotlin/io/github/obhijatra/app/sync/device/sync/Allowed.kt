// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.stability.Connection

/** What a transfer carries. Small files are those up to 1 MiB. */
internal enum class Cargo { DATA, SMALL_FILE, LARGE_FILE }

private const val SMALL_FILE = 1L shl 20

internal fun cargoOf(size: Long): Cargo = if (size <= SMALL_FILE) Cargo.SMALL_FILE else Cargo.LARGE_FILE

internal data class Conditions(
    val connection: Connection,
    /** The person pressed "Send now". */
    val manual: Boolean,
    /** The network is metered, and large files are to wait for one that is not. */
    val holdFiles: Boolean
)

internal enum class Leave {
    YES,

    /** One small piece now and then, which also measures the speed. */
    TRICKLE,
    NO
}

/** What may be sent or fetched now (contracts/stability-v1.md, "What may happen"). */
internal fun allowed(cargo: Cargo, c: Conditions): Leave = when {
    cargo == Cargo.LARGE_FILE && c.holdFiles -> Leave.NO
    c.manual || c.connection == Connection.GOOD -> Leave.YES
    c.connection != Connection.FAIR -> Leave.NO
    cargo == Cargo.LARGE_FILE -> Leave.TRICKLE
    else -> Leave.YES
}
