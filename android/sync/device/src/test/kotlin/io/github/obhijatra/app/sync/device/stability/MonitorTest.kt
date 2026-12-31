// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.stability

import io.github.obhijatra.app.sync.device.phone.Network
import io.github.obhijatra.app.sync.device.phone.NetworkFacts
import java.io.IOException
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.toList
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.UnconfinedTestDispatcher
import kotlinx.coroutines.test.currentTime
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withTimeout
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

private const val MIB = 1L shl 20
private const val MINUTE = 60_000L

@OptIn(ExperimentalCoroutinesApi::class)
class MonitorTest {
    private class MadeUpNetwork : Network {
        override val facts = MutableStateFlow(NetworkFacts(offline = false, metered = false, id = "wifi-1"))

        fun moveTo(id: String) {
            facts.value = NetworkFacts(offline = id.isEmpty(), metered = false, id = id)
        }
    }

    private val network = MadeUpNetwork()
    private val asked = mutableListOf<Long>()

    /** What the server does with a probe; by default it answers rightly after 300 milliseconds. */
    private var server: suspend () -> Boolean = {
        delay(300)
        true
    }

    private fun TestScope.monitor() = Monitor(network, { currentTime }) {
        asked += currentTime
        server()
    }

    @Test
    fun sendsThreeProbesWithPausesOfOneAndAHalfSeconds() = runTest {
        server = { true }
        val monitor = monitor()
        val seen = mutableListOf<Connection>()
        backgroundScope.launch(UnconfinedTestDispatcher(testScheduler)) { monitor.connection.toList(seen) }
        assertEquals(Connection.FAIR, monitor.check())
        assertEquals(listOf(0L, 1500L, 3000L), asked)
        assertEquals(listOf(Connection.CHECKING, Connection.FAIR), seen)
    }

    @Test
    fun sendsThemOnceWhenAskedTwice() = runTest {
        val monitor = monitor()
        val both = List(2) { async { monitor.check() } }
        assertEquals(listOf(Connection.FAIR, Connection.FAIR), both.map { it.await() })
        assertEquals(3, asked.size)
        monitor.check()
        assertEquals(6, asked.size)
    }

    @Test
    fun aCheckThatIsCancelledDoesNotSpoilTheOther() = runTest {
        val monitor = monitor()
        val first = async { monitor.check() }
        val second = async { monitor.check() }
        delay(100)
        first.cancelAndJoin()
        assertEquals(Connection.FAIR, second.await())
    }

    @Test
    fun theAnswerOfALoginPageDoesNotCount() = runTest {
        server = { false }
        assertEquals(Connection.OFFLINE, monitor().check())
    }

    @Test
    fun errorsDoNotCount() = runTest {
        server = { throw IOException("no route") }
        assertEquals(Connection.OFFLINE, monitor().check())
        server = { withTimeout(10) { awaitCancellation() } }
        assertEquals(Connection.OFFLINE, monitor().check())
    }

    @Test
    fun anAnswerAfterEightSecondsDoesNotCountAndIsNotWaitedFor() = runTest {
        server = {
            delay(8001)
            true
        }
        assertEquals(Connection.OFFLINE, monitor().check())
        server = { awaitCancellation() }
        val start = currentTime
        assertEquals(Connection.OFFLINE, monitor().check())
        assertEquals(3 * 8000L + 2 * 1500L, currentTime - start)
    }

    @Test
    fun slowAnswersMakeItWeak() = runTest {
        server = {
            delay(2500)
            true
        }
        assertEquals(Connection.WEAK, monitor().check())
    }

    @Test
    fun sendsNothingWhileTheSystemSaysThatThereIsNoNetwork() = runTest {
        network.moveTo("")
        assertEquals(Connection.OFFLINE, monitor().check())
        assertEquals(0, asked.size)
    }

    @Test
    fun becomesGoodWithTransfersAndForgetsThemOnAnotherNetwork() = runTest {
        val monitor = monitor()
        monitor.check()
        delay(10_000)
        monitor.transfer(1000, 1)
        assertEquals(0.0, monitor.speed, 0.0)
        repeat(2) { monitor.transfer(MIB, 4096) }
        assertEquals(Connection.GOOD, monitor.connection.value)
        assertEquals(2048.0, monitor.speed, 0.0)

        network.moveTo("mobile-2")
        assertEquals(0.0, monitor.speed, 0.0)
        assertEquals(Connection.CHECKING, monitor.refresh())
        network.moveTo("")
        assertEquals(Connection.OFFLINE, monitor.refresh())
        // Back on the first network it is still another stay.
        network.moveTo("wifi-1")
        assertEquals(Connection.CHECKING, monitor.refresh())
    }

    @Test
    fun paysNoAttentionWhenOnlyThePriceOfTheNetworkChanges() = runTest {
        val monitor = monitor()
        monitor.check()
        network.facts.value = network.facts.value.copy(metered = true)
        assertEquals(Connection.FAIR, monitor.refresh())
    }

    @Test
    fun saysSoAsSoonAsRequestsFail() = runTest {
        val monitor = monitor()
        monitor.check()
        val verdicts = List(4) {
            monitor.request(ok = false, ms = 0)
            monitor.connection.value
        }
        assertEquals(listOf(Connection.FAIR, Connection.WEAK, Connection.WEAK, Connection.OFFLINE), verdicts)
    }

    @Test
    fun requestsThatWorkKeepItGoingWithoutProbes() = runTest {
        val monitor = monitor()
        monitor.check()
        delay(MINUTE + 1)
        monitor.request(ok = true, ms = 100)
        assertEquals(Connection.FAIR, monitor.connection.value)
        delay(MINUTE)
        assertEquals(Connection.FAIR, monitor.refresh())
        delay(1)
        assertEquals(Connection.CHECKING, monitor.refresh())
    }

    @Test
    fun countsOnlyWhatBeganOnThisNetwork() = runTest {
        val monitor = monitor()
        delay(20_000)
        network.moveTo("mobile-2")
        monitor.refresh()
        monitor.check()
        // Uploads that the move cut off or slowed down.
        repeat(5) { monitor.request(ok = false, ms = 10_000) }
        repeat(2) { monitor.transfer(MIB, 10_000) }
        assertEquals(Connection.FAIR, monitor.connection.value)
        assertEquals(0.0, monitor.speed, 0.0)
        repeat(2) { monitor.transfer(MIB, 1000) }
        assertEquals(Connection.GOOD, monitor.connection.value)
    }

    @Test
    fun beginsACheckAgainWhenThePhoneMovesDuringAProbe() = runTest {
        val monitor = monitor()
        server = {
            delay(300)
            if (asked.size == 2) network.moveTo("mobile-2")
            // The first network was a dead one.
            network.facts.value.id == "mobile-2"
        }
        assertEquals(Connection.FAIR, monitor.check())
        assertEquals(5, asked.size)
    }

    @Test
    fun beginsACheckAgainWhenThePhoneMovesBetweenProbes() = runTest {
        val monitor = monitor()
        val check = async { monitor.check() }
        delay(2500)
        network.moveTo("mobile-2")
        monitor.refresh()
        assertEquals(Connection.FAIR, check.await())
        assertEquals(5, asked.size)
    }

    @Test
    fun endsACheckWhenTheNetworkGoesAway() = runTest {
        val monitor = monitor()
        val check = async { monitor.check() }
        delay(1000)
        network.moveTo("")
        assertEquals(Connection.OFFLINE, check.await())
        assertEquals(1, asked.size)
    }

    @Test
    fun aPhoneThatMovesAllTheTimeStillGetsAResult() = runTest {
        server = {
            network.moveTo("cell-${asked.size}")
            true
        }
        assertEquals(Connection.CHECKING, monitor().check())
        assertEquals(9, asked.size)
    }

    @Test
    fun cancellingACheckEndsIt() = runTest {
        server = { awaitCancellation() }
        val check = async { monitor().check() }
        delay(100)
        check.cancelAndJoin()
        assertTrue(check.isCancelled)
        assertEquals(100, currentTime)
    }

    @Test
    fun manySamplesJudgeLikeTheContractAndStayFew() = runTest {
        val monitor = monitor()
        monitor.check()
        repeat(500) { n ->
            delay(100)
            monitor.request(ok = n % 25 != 0, ms = 50)
            monitor.transfer(MIB, 1000 + n.toLong())
        }
        assertEquals(Connection.GOOD, monitor.connection.value)
        val all = List(500) { n -> Transfer(n.toLong(), MIB, 1000 + n.toLong()) }
        assertEquals(speedOf(all, 500), monitor.speed, 1e-9)
        assertFalse(monitor.speed == 0.0)
    }
}
