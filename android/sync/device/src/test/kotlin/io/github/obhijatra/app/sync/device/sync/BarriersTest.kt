// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.uuid
import io.github.obhijatra.app.sync.device.BackgroundResult
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.SyncState.Activity
import io.github.obhijatra.app.sync.device.phone.NetworkFacts
import io.github.obhijatra.app.sync.device.stability.Connection
import io.github.obhijatra.app.sync.device.vault.assertFails
import kotlinx.coroutines.awaitCancellation
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** What keeps the app from its server although there is a connection, and what only the person can change. */
class BarriersTest {
    private val host = "survey.example.org"

    /** Mostly nothing comes back from a network that is closed to the app. Some phones say so at once. */
    private val silence: Line = { awaitCancellation() }

    private fun Field.closed(what: Line = silence) {
        line = what
        phone.network.closedTo = host
    }

    private fun Field.opened() {
        direct()
        phone.network.closedTo = null
        engine.networkOpened()
    }

    @Test
    fun `says that the phone keeps the app from the server`() {
        for (what in listOf(silence, noNetwork)) {
            atWork {
                closed(what)
                record()
                pass(MINUTES)
                assertEquals(Code.LOCAL_NETWORK_CLOSED to 1, state.error to state.unsent)
                assertEquals(Code.LOCAL_NETWORK_CLOSED, sync().error)
            }
        }
    }

    @Test
    fun `asks the phone only after a failure, and only about the server`() = atWork {
        record()
        sync()
        assertEquals(emptyList<String>(), phone.network.asked)
        line = silence
        record()
        pass(MINUTES)
        assertEquals(setOf(host), phone.network.asked.toSet())
        assertEquals(0, state.connection.compareTo(Connection.OFFLINE))
        assertTrue(state.error != Code.LOCAL_NETWORK_CLOSED)
    }

    @Test
    fun `does not take it for a bad line, and goes on at once when the network is open`() = atWork {
        closed()
        val made = record()
        pass(60 * MINUTES)
        // Not in the middle of a check, which would count what it has seen so far.
        while (state.activity != Activity.IDLE) pass(1000)
        assertEquals(Connection.CHECKING, state.connection)
        opened()
        pass(10_000)
        // As good as a line can be on which nothing large has gone yet.
        assertEquals(Connection.FAIR, state.connection)
        assertNull(state.error)
        assertTrue(made.instance in server.packages.records)
    }

    @Test
    fun `finds out that the network is open also when nothing waits`() = atWork {
        pass(20 * MINUTES)
        closed()
        sync()
        assertEquals(Code.LOCAL_NETWORK_CLOSED, state.error)
        opened()
        pass(10_000)
        assertNull(state.error)
    }

    @Test
    fun `says no more of it on another network`() = atWork {
        closed()
        sync()
        direct()
        networkChanged(NetworkFacts(offline = true, metered = false, id = ""))
        assertNull(state.error)
    }

    @Test
    fun `work in the background ends quietly, and whoever opens the app is told`() = atWork {
        closed()
        record()
        close()
        wake()
        val start = phone.now()
        assertEquals(BackgroundResult.LATER, device.sendInBackground())
        assertTrue("${phone.now() - start} ms", phone.now() - start < MINUTES)
        openAgain(unlock = false)
        pass(MINUTES)
        assertEquals(Code.LOCAL_NETWORK_CLOSED, state.error)
    }

    @Test
    fun `says so to whoever wants to join`() = atWork {
        val link = readLink(server.link(server.newCode(uuid(), "Another Collector")))
        closed()
        assertFails(Code.LOCAL_NETWORK_CLOSED) { device.enrol(link) }
        direct()
        device.enrol(link)
    }

    /** A date that is far wrong and an authority that the phone does not know end in the same error. */
    @Test
    fun `tells a certificate that the phone does not accept from a missing connection`() = atWork {
        val link = readLink(server.link(server.newCode(uuid(), "Another Collector")))
        line = { throw DeviceError(Code.CERTIFICATE_REFUSED) }
        val made = record()
        pass(MINUTES)
        assertEquals(1, state.unsent)
        assertEquals(Code.CERTIFICATE_REFUSED, state.error)
        assertEquals(Code.CERTIFICATE_REFUSED, sync().error)
        assertFails(Code.CERTIFICATE_REFUSED) { device.enrol(link) }
        direct()
        pass(6 * MINUTES)
        assertNull(state.error)
        assertTrue(made.instance in server.packages.records)
    }

    @Test
    fun `says no more of the certificate when it is only the line`() = atWork {
        line = { throw DeviceError(Code.CERTIFICATE_REFUSED) }
        record()
        assertEquals(Code.CERTIFICATE_REFUSED, sync().error)
        line = noNetwork
        pass(6 * MINUTES)
        assertTrue("${state.error}", state.error != Code.CERTIFICATE_REFUSED)
    }
}
