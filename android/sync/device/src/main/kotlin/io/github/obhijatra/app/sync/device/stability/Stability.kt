// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.stability

// contracts/stability-v1.md as one pure function. Every platform passes contracts/vectors/stability.json.

enum class Connection { OFFLINE, CHECKING, WEAK, FAIR, GOOD }

/** Something that was noticed at a time in milliseconds. */
sealed interface Sample {
    val at: Long
}

/** A sample that worked or did not. */
sealed interface Attempt : Sample {
    val ok: Boolean
}

/** [rtt] is in milliseconds and only read when [ok]. */
data class Probe(override val at: Long, override val ok: Boolean, val rtt: Long) : Attempt

data class RequestSample(override val at: Long, override val ok: Boolean) : Attempt

data class Transfer(override val at: Long, val bytes: Long, val ms: Long) : Sample

data class Samples(
    val now: Long,
    val osOffline: Boolean,
    val previous: Connection,
    val probes: List<Probe>,
    val requests: List<RequestSample>,
    val transfers: List<Transfer>
)

private const val MINUTE = 60_000L
internal const val PROBES_COUNT_FOR = MINUTE
internal const val RESULTS_COUNT_FOR = 10 * MINUTE
internal const val TRANSFERS_COUNT_FOR = 15 * MINUTE

internal const val NEWEST_RESULTS = 20
internal const val SMALLEST_TRANSFER = 64L * 1024
private const val FEWEST_TRANSFERRED = 393_216L

fun judge(s: Samples): Connection {
    if (s.osOffline) return Connection.OFFLINE

    val probes = s.probes.recent(s.now, PROBES_COUNT_FOR)
    if (probes.size < 3) {
        val works = s.requests.recent(s.now, PROBES_COUNT_FOR).lastOrNull()?.ok == true
        val worked = s.previous == Connection.FAIR || s.previous == Connection.GOOD
        if (!works || !worked) return Connection.CHECKING
    } else if (probes.takeLast(3).count { it.ok } < 2) {
        return Connection.OFFLINE
    }

    // At the same moment a request counts as newer than a probe.
    val results = (s.probes + s.requests).recent(s.now, RESULTS_COUNT_FOR).takeLast(NEWEST_RESULTS)
    val success = results.count { it.ok }.toDouble() / results.size
    if (success < 0.5) return Connection.OFFLINE

    val rtt = median(probes.filter { it.ok }.map { it.rtt })
    if (rtt >= 2500 || success < 0.7) return Connection.WEAK

    val speed = speedOf(s.transfers, s.now)
    val stays = s.previous == Connection.GOOD && speed >= 192 && success >= 0.8
    return if (stays || (speed >= 256 && success >= 0.9)) Connection.GOOD else Connection.FAIR
}

/** Smoothed speed in kbit/s, or 0 while there are too few transfers to say. */
fun speedOf(transfers: List<Transfer>, now: Long): Double {
    val used = transfers.recent(now, TRANSFERS_COUNT_FOR).filter { it.bytes >= SMALLEST_TRANSFER }
    if (used.size < 2 || used.sumOf { it.bytes } < FEWEST_TRANSFERRED) return 0.0
    return used.map { it.bytes * 8.0 / maxOf(1, it.ms) }.reduce { s, next -> 0.5 * s + 0.5 * next }
}

/** Samples taken in the last [ms] milliseconds, oldest first. Samples from the future do not count. */
private fun <T : Sample> List<T>.recent(now: Long, ms: Long): List<T> =
    filter { it.at <= now && now - it.at <= ms }.sortedBy { it.at }

/** 0 when there is nothing to measure. */
private fun median(values: List<Long>): Double {
    if (values.isEmpty()) return 0.0
    val sorted = values.sorted()
    val middle = sorted.size / 2
    return if (sorted.size % 2 == 1) sorted[middle].toDouble() else (sorted[middle - 1] + sorted[middle]) / 2.0
}
