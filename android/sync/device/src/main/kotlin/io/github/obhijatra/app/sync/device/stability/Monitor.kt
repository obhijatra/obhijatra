// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.stability

import io.github.obhijatra.app.sync.device.phone.Network
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.delay
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withTimeoutOrNull

private const val PROBES_AT_ONCE = 3
private const val ENOUGH_BACK = 2
private const val BETWEEN_PROBES_MS = 1500L
private const val SLOWEST_PROBE_MS = 8000L

/** A phone that goes from network to network does not keep a check busy for ever. */
private const val MOST_PROBES = 9

/** Older transfers weigh nothing any more in the smoothed speed. */
private const val NEWEST_TRANSFERS = 60

/** Where finished requests are reported; the connection check learns from them. Any thread may call. */
interface Witness {
    /** A request other than a probe ended after [ms] milliseconds. A signed refusal counts as [ok]. */
    fun request(ok: Boolean, ms: Long)

    /** That many bytes went up or came down in [ms] milliseconds. */
    fun transfer(bytes: Long, ms: Long)
}

/**
 * Collects what is known about the connection to one server and says what it is good for.
 *
 * What was measured on one network says nothing about the next: when the phone has moved, everything is
 * forgotten, and what began before the move and ends after it is not counted.
 *
 * Times are those of [elapsed] (see Phone), so that setting the clock changes nothing. [probe] asks the
 * server for a sign of life and gives false when something else answered; it may throw.
 */
class Monitor(private val network: Network, private val elapsed: () -> Long, private val probe: suspend () -> Boolean) :
    Witness {
    /** One stay on one network. */
    private class Stay(val network: String, val since: Long)

    private val lock = Any()
    private val probes = ArrayDeque<Probe>()
    private val requests = ArrayDeque<RequestSample>()
    private val transfers = ArrayDeque<Transfer>()
    private var stay = Stay(network.facts.value.id, elapsed())

    private val checking = Mutex()

    /** At least two of the three probes of the last check came back. Whatever else was sent says nothing here. */
    @Volatile
    var gotThrough = false
        private set

    @Volatile
    private var checksDone = 0

    private val verdict = MutableStateFlow(Connection.CHECKING)

    /** The last verdict, for screens. Before something is sent, ask [refresh]. */
    val connection: StateFlow<Connection> = verdict.asStateFlow()

    /** Smoothed speed in kbit/s, 0 while unknown. */
    val speed: Double get() = synchronized(lock) {
        noticeMove()
        speedOf(transfers, elapsed())
    }

    /**
     * Judges again: samples lose their value as time passes, and the phone may have moved. Also to be called
     * whenever the facts of the network change.
     */
    fun refresh(): Connection = synchronized(lock) {
        noticeMove()
        val offline = network.facts.value.offline
        judge(Samples(elapsed(), offline, verdict.value, probes, requests, transfers)).also { verdict.value = it }
    }

    /**
     * The system has just started work because there is a network now. What failed before then says little, so a
     * connection that looked bad is judged anew, as in an app that was not running.
     */
    fun giveAnotherChance() = synchronized(lock) {
        when (refresh()) {
            Connection.GOOD, Connection.FAIR -> {}
            else -> startAgain()
        }
    }

    /** Sends three probes and judges the connection. Whoever asks during a check gets the result of that one. */
    suspend fun check(): Connection {
        val before = checksDone
        return checking.withLock {
            if (checksDone == before) {
                sendProbes()
                checksDone++
            }
            refresh()
        }
    }

    override fun request(ok: Boolean, ms: Long) = learn(ms) { now ->
        requests.addNewest(RequestSample(now, ok), NEWEST_RESULTS)
    }

    override fun transfer(bytes: Long, ms: Long) = learn(ms) { now ->
        if (bytes >= SMALLEST_TRANSFER) transfers.addNewest(Transfer(now, bytes, ms), NEWEST_TRANSFERS)
    }

    /** Three on the same network: after a move the count begins again. */
    private suspend fun sendProbes() {
        gotThrough = false
        var on: Stay? = null
        val back = mutableListOf<Boolean>()
        repeat(MOST_PROBES) { sent ->
            if (sent > 0) delay(BETWEEN_PROBES_MS)
            if (network.facts.value.offline) return
            if (stayNow() !== on) back.clear()
            on = stayNow()
            val isBack = sendProbe()
            if (stayNow() === on) back += isBack
            if (back.size == PROBES_AT_ONCE) {
                gotThrough = back.count { it } >= ENOUGH_BACK
                return
            }
        }
    }

    /** True if it came back in time. */
    private suspend fun sendProbe(): Boolean {
        val start = elapsed()
        val right = try {
            withTimeoutOrNull(SLOWEST_PROBE_MS) { probe() } == true
        } catch (_: Exception) {
            currentCoroutineContext().ensureActive()
            false
        }
        val rtt = elapsed() - start
        // An answer that takes longer proves nothing, however right it is.
        val isBack = right && rtt <= SLOWEST_PROBE_MS
        learn(rtt) { now -> probes.addNewest(Probe(now, isBack, rtt), NEWEST_RESULTS) }
        return isBack
    }

    /** Adds something that took [ms] milliseconds until now, unless it began on another network. */
    private inline fun learn(ms: Long, add: (now: Long) -> Unit) = synchronized(lock) {
        val now = elapsed()
        if (now - ms >= stayNow().since) add(now)
        refresh()
        Unit
    }

    private fun stayNow(): Stay = synchronized(lock) {
        noticeMove()
        stay
    }

    private fun noticeMove() {
        if (network.facts.value.id != stay.network) startAgain()
    }

    private fun startAgain() {
        stay = Stay(network.facts.value.id, elapsed())
        probes.clear()
        requests.clear()
        transfers.clear()
        verdict.value = Connection.CHECKING
    }

    private fun <T> ArrayDeque<T>.addNewest(sample: T, most: Int) {
        if (size == most) removeFirst()
        addLast(sample)
    }
}
