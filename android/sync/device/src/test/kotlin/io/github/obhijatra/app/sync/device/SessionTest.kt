// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device

import io.github.obhijatra.app.sync.device.phone.PhoneFault
import io.github.obhijatra.app.sync.device.session.MadeUpApp
import io.github.obhijatra.app.sync.device.sync.readLink
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.assertFails
import java.io.IOException
import kotlin.time.Duration.Companion.minutes
import kotlinx.coroutines.async
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.launchIn
import kotlinx.coroutines.flow.onEach
import kotlinx.coroutines.test.runTest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

/** Who is asked for a PIN, who is working, and until when. */
class SessionTest {
    @get:Rule
    val folder = TemporaryFolder()

    private fun app(test: suspend MadeUpApp.() -> Unit) = runTest(timeout = 2.minutes) {
        val app = MadeUpApp(folder.root, testScheduler)
        try {
            app.test()
        } finally {
            app.scope.cancel()
        }
    }

    private val MadeUpApp.now get() = session.now.value

    @Test
    fun `a new phone knows nobody`() = app {
        assertFalse(now.started)
        session.start()
        assertEquals(Now(started = true), now)
        assertNull(session.sync.first())
    }

    @Test
    fun `whoever joined is working until the store is locked`() = app {
        val engine = join("Test Collector")
        assertSame(engine, now.working)
        assertEquals("Test Collector", now.person?.name)
        session.lock()
        assertNull(now.working)
        assertEquals("Test Collector", now.person?.name)
        assertFails(DeviceError.Code.WRONG_PIN) { session.unlock("999888") }
        assertNull(now.working)
        session.unlock(GOOD_PIN)
        assertSame(engine, now.working)
        // An order from the office does not go through the session.
        server.order("c-1", """{"type":"lock"}""")
        engine.sendNow()
        delay(60_000)
        assertNull(now.working)
    }

    @Test
    fun `the person who worked last is asked for the PIN after a new start`() = app {
        join("Test Collector A")
        val second = join("Test Collector B").vault.person
        session.choose(now.people.first { it.name.endsWith("A") }.id)
        assertNull(now.working)
        openAgain()
        assertNull(now.working)
        assertEquals(second, now.person?.id)
        assertEquals(listOf("Test Collector A", "Test Collector B"), now.people.map { it.name })
        session.choose(now.people.first().id)
        session.unlock(GOOD_PIN)
        openAgain()
        assertEquals("Test Collector A", now.person?.name)
    }

    @Test
    fun `changing the person locks the store of the other one`() = app {
        val first = join("Test Collector A")
        val second = join("Test Collector B")
        assertSame(second, now.working)
        first.vault.unlock(GOOD_PIN)
        session.choose(first.vault.person)
        assertFalse(second.vault.unlocked.value)
        assertEquals("Test Collector A", now.person?.name)
    }

    @Test
    fun `whoever joins while somebody is working locks them out, and an open form saves first`() = app {
        val first = join("Test Collector A")
        var isSaved = false
        first.vault.beforeLock { isSaved = first.vault.unlocked.value }
        val second = join("Test Collector B")
        assertTrue(isSaved)
        assertFalse(first.vault.unlocked.value)
        delay(1_000)
        assertSame(second, now.working)
        assertTrue(second.vault.unlocked.value)
    }

    @Test
    fun `a code that was accepted is remembered until there is a PIN`() = app {
        session.start()
        device.enrol(readLink(link("Test Collector")))
        openAgain()
        val unfinished = checkNotNull(now.unfinished)
        assertEquals("Test Collector", unfinished.person)
        session.work(device.createVault(unfinished.id, GOOD_PIN))
        assertNull(now.unfinished)
        assertEquals("Test Collector", now.person?.name)
    }

    @Test
    fun `a store that the office has emptied is gone, and the next person is told`() = app {
        join("Test Collector A")
        val second = join("Test Collector B")
        val id = server.devices.values.last().id
        server.order("c-1", """{"type":"wipe","records":"send"}""", id)
        second.sendNow()
        delay(10 * 60_000)
        assertNull(now.working)
        assertEquals("Test Collector A", now.person?.name)
        assertTrue(now.emptied)
        session.unlock(GOOD_PIN)
        assertFalse(now.emptied)
    }

    @Test
    fun `whoever leaves is not missed`() = app {
        val engine = join()
        session.remove(engine.vault.person)
        assertEquals(Now(started = true), now)
        assertNull(last.id)
    }

    @Test
    fun `sending is seen also while the app is locked`() = app {
        val engine = join()
        val seen = mutableListOf<SyncState?>()
        val watching = session.sync.onEach { seen += it }.launchIn(scope)
        delay(1)
        session.lock()
        line = { throw IOException("cut") }
        val sending = scope.async { engine.sendNow() }
        sending.await()
        delay(1)
        assertEquals(engine.state.value, seen.last())
        assertTrue(seen.last()?.locked == true)
        watching.cancel()
    }

    @Test
    fun `a phone whose storage cannot be read says so, and starts later`() = app {
        phone.databases.fault = { throw PhoneFault(FULL) }
        session.start()
        assertEquals(DeviceError.Code.STORAGE_FULL, now.failure?.code)
        assertFalse(now.started)
        phone.databases.fault = {}
        session.start()
        assertNull(now.failure)
        assertTrue(now.started)
    }

    private companion object {
        val FULL = PhoneFault.Code.STORAGE_FULL
    }
}
