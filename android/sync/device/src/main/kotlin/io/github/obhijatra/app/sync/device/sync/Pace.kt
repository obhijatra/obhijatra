// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.vault.LearnedSizes
import kotlin.math.roundToLong

// How much to send at once, and how long to wait after a failure (contracts/osp-v1.md, section 7, and
// contracts/stability-v1.md).

private const val KIB = 1L shl 10
internal const val SMALLEST_CHUNK = 64 * KIB
internal const val FIRST_CHUNK = 256 * KIB
internal const val LARGEST_CHUNK = 4096 * KIB
private const val AIM_MS = 10_000L

/** Twice as long as a request should take. */
internal const val DRAGS_AFTER_MS = 2 * AIM_MS

/** For this long nothing as large goes again as what did not get through. */
private const val LOST_FOR_MS = 15 * 60_000L
private const val TRICKLE_EVERY_MS = 30_000L

internal enum class Way { UP, DOWN }

/**
 * Chooses the size of the next chunk, about ten seconds at the measured speed, and how often a small piece of a
 * large file may go over a connection that is only fair. [speed] gives kbit/s, or 0 while it is unknown.
 */
internal class Pace(private val elapsed: () -> Long, private val speed: () -> Double) {
    /** The most to send at once: half after a request that did not get through, and more again step by step. */
    private var limit = LARGEST_CHUNK

    /** The size of what did not get through, and until when nothing as large goes. */
    private var lost = Long.MAX_VALUE
    private var lostUntil = 0L

    /** When the phone last reported another network. */
    private var movedAt = 0L

    /** What something on the way lets pass at most, as far as that is known since somebody opened the app. */
    private var most = LARGEST_CHUNK
    private var isOpened = false
    private var trickledAt: Long? = null

    /** A request that is still under way and takes longer than it should. */
    private var dragging: UnderWay? = null

    /** Something of this has changed since [learned] was asked last. */
    private var isNew = false

    /** Which way the last small piece of a large file went, so that both ways can take turns. */
    var trickled = Way.UP
        private set

    val chunk: Long
        get() {
            val speed = speed()
            val wanted = if (speed > 0) (speed * AIM_MS / 8).toLong() else FIRST_CHUNK
            return minOf(most, maxOf(SMALLEST_CHUNK, minOf(wanted, limit) / KIB * KIB))
        }

    /** Size of a small piece of a large file. */
    val trickle: Long get() = minOf(FIRST_CHUNK, chunk)

    /** Milliseconds until the next small piece of a large file may go. */
    val trickleWait: Long
        get() = trickledAt?.let { (it + TRICKLE_EVERY_MS - elapsed()).coerceAtLeast(0) } ?: 0

    /** To be called when a request of this [size] begins. What it gives is to be told how that ended. */
    fun begin(size: Long) = UnderWay(size, since = elapsed())

    inner class UnderWay(val size: Long, private val since: Long) {
        /**
         * It takes much longer than it should. Until it is over, what is [learned] says that it did not get through:
         * the app may be ended before a line that has gone silent is given up, and then nobody notes that any more.
         */
        fun drags() {
            // What is as small as can be goes again as it is.
            if (size <= SMALLEST_CHUNK) return
            dragging = this
            isNew = true
        }

        /** It is over, or [isBrokenOff] because the app, or its time in the background, is at an end. */
        fun ended(isBrokenOff: Boolean) {
            if (dragging !== this) return
            dragging = null
            isNew = true
            if (isBrokenOff) lose(size)
        }

        /** Twice as much may go next time if this shows that it would be in time. */
        fun passed() {
            val now = elapsed()
            val next = limit * 2
            val inTime = size * AIM_MS / maxOf(1, now - since)
            if (size < limit / 2 || inTime < next) return
            if (limit == LARGEST_CHUNK || (next >= lost && lostUntil > now)) return
            limit = minOf(next, LARGEST_CHUNK)
            isNew = true
        }

        /**
         * It did not work. If that can be because it takes too long, or is too large for something on the way, the
         * next ones are smaller. True if the same is worth another try at once.
         */
        fun failed(e: DeviceError): Boolean {
            // What is as small as can be does not fail because of its size.
            if (size <= SMALLEST_CHUNK) return false
            if (e.isTooSlow) {
                // What broke together with an earlier network may get through on this one.
                if (since >= movedAt) lose(size) else limit = limitWithout(size)
                isNew = true
            }
            if (!e.isTooLargeOnTheWay) return false
            // A manifest alone can be larger than what is known to pass.
            most = minOf(most, maxOf(size / 2 / KIB * KIB, SMALLEST_CHUNK))
            isNew = true
            return true
        }
    }

    /** What to send at once and what not to try for a while, once a request of this [size] did not get through. */
    private fun lose(size: Long) {
        limit = limitWithout(size)
        lost = lostWith(size)
        lostUntil = elapsed() + LOST_FOR_MS
    }

    private fun limitWithout(size: Long) = minOf(limit, maxOf(size / 2, SMALLEST_CHUNK))

    private fun lostWith(size: Long) = if (lostUntil > elapsed()) minOf(lost, size) else size

    /**
     * The phone reports another network. What did not get through on the last one may get through on this one, but the
     * size still grows step by step: mobile data are another network after every gap in the signal. What a proxy lets
     * pass stays as it is, because that may stand in front of the server.
     */
    fun networkChanged() {
        movedAt = elapsed()
        if (lostUntil <= movedAt) return
        lostUntil = 0
        isNew = true
    }

    /** Somebody has opened the app, so what a proxy lets pass is to be found out anew. */
    fun opened() {
        isOpened = true
        if (most == LARGEST_CHUNK) return
        most = LARGEST_CHUNK
        isNew = true
    }

    /**
     * What was learned, if that has changed since this was asked last. Android ends an app in the background after
     * every try, and many people open it for a few minutes at a time. One that begins with large requests again each
     * time never gets a file over a line that cuts them. [now] is the time by the phone's clock, which goes on when
     * the phone is switched off.
     */
    fun learned(now: Long): LearnedSizes? {
        if (!isNew) return null
        isNew = false
        val size = dragging?.size ?: return LearnedSizes(limit, lost, lostUntil = now + lostUntil - elapsed(), most)
        return LearnedSizes(limitWithout(size), lostWith(size), lostUntil = now + LOST_FOR_MS, most)
    }

    /** Goes on with what was [learned], whoever starts the app. Only the proxy gets another chance; see [opened]. */
    fun recall(was: LearnedSizes, now: Long) {
        limit = was.limit
        lost = was.lost
        val left = was.lostUntil - now
        lostUntil = elapsed() + left.coerceIn(0, LOST_FOR_MS)
        // The clock was set back. That is to be stored, or the time would begin anew at every start.
        isNew = left > LOST_FOR_MS
        if (!isOpened) most = was.most
        if (was.most < most) isNew = true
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
