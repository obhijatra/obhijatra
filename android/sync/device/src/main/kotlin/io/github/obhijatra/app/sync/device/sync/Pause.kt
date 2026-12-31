// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.phone.Phone

/** How long the work, or one part of it, waits after a fault: longer after every one in a row. */
internal class Pause(private val phone: Phone) {
    /** Why it waits, or why it did not work the last time; null after a success. */
    var fault: Throwable? = null
        private set

    /** When it may be tried again, in the time of [Phone.elapsed]. */
    var until = 0L
        private set

    /** Until then the server itself asked to be left alone. Only the person may ask it earlier. */
    private var askedUntil = 0L
    private var failures = 0

    val isOver: Boolean get() = until <= phone.elapsed()

    /** Milliseconds until then, or [Plan.NEVER] if it does not wait. */
    val wait: Long get() = if (isOver) Plan.NEVER else until - phone.elapsed()

    /** Something got through, so the next fault is the first of a new row. */
    fun progress() {
        failures = 0
    }

    fun begin(reason: Throwable) {
        val waitMs = (reason as? DeviceError)?.facts?.waitMs ?: 0
        val now = phone.elapsed()
        fault = reason
        until = now + waitAfter(++failures, phone.random(), waitMs)
        // The rest of the wait is this phone's own idea, and ends when the connection becomes better.
        askedUntil = minOf(until, now + waitMs)
    }

    /** Lets the next try come at once, as if it were the first. */
    fun cut(byPerson: Boolean) {
        if (byPerson) askedUntil = 0
        failures = 0
        until = askedUntil
    }

    /** It worked. */
    fun end() {
        cut(byPerson = true)
        fault = null
    }
}
