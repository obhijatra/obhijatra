// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import kotlin.math.roundToLong

// How much to send at once, and how long to wait after a failure (contracts/osp-v1.md, section 7, and
// contracts/stability-v1.md).

private const val KIB = 1L shl 10
internal const val SMALLEST_CHUNK = 64 * KIB
internal const val FIRST_CHUNK = 256 * KIB
internal const val LARGEST_CHUNK = 4096 * KIB
private const val AIM_SECONDS = 10

/** So many chunks have to get through before one of twice the size is tried on a line that has broken. */
private const val ENOUGH_PASSED = 3
private const val TRICKLE_EVERY_MS = 30_000L

internal enum class Way { UP, DOWN }

/**
 * Chooses the size of the next chunk, about ten seconds at the measured speed, and how often a small piece of a
 * large file may go over a connection that is only fair. [speed] gives kbit/s, or 0 while it is unknown.
 */
internal class Pace(private val elapsed: () -> Long, private val speed: () -> Double) {
    /** No larger one is tried for now, because one of twice this size did not get through. */
    private var most = LARGEST_CHUNK

    /** How many of that size have got through since. */
    private var passed = 0
    private var trickledAt: Long? = null

    /** Which way the last small piece of a large file went, so that both ways can take turns. */
    var trickled = Way.UP
        private set

    val chunk: Long
        get() {
            val speed = speed()
            val wanted = if (speed > 0) (speed * 1000 * AIM_SECONDS / 8).toLong() else FIRST_CHUNK
            return (minOf(wanted, most) / KIB * KIB).coerceIn(SMALLEST_CHUNK, LARGEST_CHUNK)
        }

    /** Size of a small piece of a large file. */
    val trickle: Long get() = minOf(FIRST_CHUNK, most)

    /** Milliseconds until the next small piece of a large file may go. */
    val trickleWait: Long
        get() = trickledAt?.let { (it + TRICKLE_EVERY_MS - elapsed()).coerceAtLeast(0) } ?: 0

    /** A request of this [size] got lost. If even a small one does, its size was not the trouble. */
    fun failed(size: Long) {
        passed = 0
        if (size > SMALLEST_CHUNK) most = minOf(most, maxOf(size / 2, SMALLEST_CHUNK))
    }

    /** One of this [size] got through. A smaller one than what is tried says nothing about larger ones. */
    fun passed(size: Long) {
        if (size / KIB * KIB < chunk || ++passed < ENOUGH_PASSED) return
        passed = 0
        most = minOf(most * 2, LARGEST_CHUNK)
    }

    /** This is another line: nobody knows yet what it can carry. */
    fun startAgain() {
        passed = 0
        most = LARGEST_CHUNK
    }

    fun trickle(way: Way) {
        trickledAt = elapsed()
        trickled = way
    }
}

private const val FIRST_WAIT_MS = 30_000L
private const val LONGEST_WAIT_MS = 6 * 3_600_000L
private const val SPREAD = 0.2

/** True when the time of the next try has come, or is further away than any wait: the clock was set back. */
internal fun isDue(nextAt: Long, now: Long): Boolean = nextAt <= now || nextAt - now > LONGEST_WAIT_MS * (1 + SPREAD)

/**
 * The wait after the given number of failures in a row: doubling from 30 seconds to 6 hours, spread by 20% either
 * way so that a whole office does not come back at the same moment. [random] is 0 to 1.
 */
internal fun waitAfter(failures: Int, random: Double, atLeastMs: Long = 0): Long {
    val wait = minOf(LONGEST_WAIT_MS, FIRST_WAIT_MS shl (failures - 1).coerceIn(0, 20))
    val spread = (wait * (1 - SPREAD + 2 * SPREAD * random)).roundToLong()
    return maxOf(spread, minOf(atLeastMs, LONGEST_WAIT_MS))
}
