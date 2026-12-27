// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device

import io.github.obhijatra.app.sync.device.DeviceError.Code

/**
 * True for a fault of one thing: it cannot be read here any more, or there is no room for it. That says nothing about
 * the things next to it.
 */
internal val Throwable.isOwnFault: Boolean
    get() = isCode(Code.DAMAGED, Code.STORAGE_UNAVAILABLE, Code.STORAGE_FULL)

/**
 * Does the same with one thing after the other. One that has a fault of its own does not keep the others from their
 * turn. Returns the first such fault, for whoever has to report it.
 */
internal inline fun <T> each(all: Iterable<T>, work: (T) -> Unit): DeviceError? {
    var fault: DeviceError? = null
    for (one in all) {
        try {
            work(one)
        } catch (e: DeviceError) {
            if (!e.isOwnFault) throw e
            fault = fault ?: e
        }
    }
    return fault
}

/** What has been read, or null if it is damaged. */
internal inline fun <T> unlessDamaged(read: () -> T): T? = try {
    read()
} catch (e: DeviceError) {
    if (!e.isCode(Code.DAMAGED)) throw e
    null
}

/** For a note that nothing depends on: without room for it, everything goes on. */
internal inline fun ifRoom(note: () -> Unit) {
    try {
        note()
    } catch (e: DeviceError) {
        if (!e.isCode(Code.STORAGE_FULL)) throw e
    }
}
