// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.core.crypto.StretchCost
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code.KEYS_UNAVAILABLE
import io.github.obhijatra.app.sync.device.DeviceError.Code.LOCKED
import io.github.obhijatra.app.sync.device.DeviceError.Code.PIN_LOCKED
import io.github.obhijatra.app.sync.device.DeviceError.Code.PIN_TOO_SHORT
import io.github.obhijatra.app.sync.device.DeviceError.Code.PIN_TOO_SIMPLE
import io.github.obhijatra.app.sync.device.DeviceError.Code.PIN_WAIT
import io.github.obhijatra.app.sync.device.DeviceError.Code.WRONG_PIN
import io.github.obhijatra.app.sync.device.ErrorFacts
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import java.util.concurrent.CountDownLatch
import java.util.concurrent.atomic.AtomicBoolean
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.yield
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

private const val SECOND = 1000L
private const val MINUTE = 60 * SECOND
private const val YEAR = 365 * 24 * 60 * MINUTE

class PinsTest {
    @Test
    fun `new PINs are long enough and not too simple`() {
        val problems = mapOf(
            "48291" to PIN_TOO_SHORT,
            "" to PIN_TOO_SHORT,
            "111111" to PIN_TOO_SIMPLE,
            "123456" to PIN_TOO_SIMPLE,
            "987654" to PIN_TOO_SIMPLE,
            "\u09e7\u09e8\u09e9\u09ea\u09eb\u09ec" to PIN_TOO_SIMPLE,
            "\u09ea\u09ee\u09e8\u09ef\u09e7\u09eb" to null,
            "482915" to null,
            "112233" to null,
            "correct horse" to null
        )
        assertEquals(problems, problems.mapValues { (pin) -> pinProblem(pin, 6) })
        assertEquals("482915", normalisePin(" \u09ea\u09ee\u09e8\uff19\uff11\u09eb "))
    }

    @Test
    fun `the check costs about half a second and never less than the floor`() {
        val floor = StretchCost(memory = 19_456, passes = 2, lanes = 1)
        assertEquals(floor, costFor(ms = 5000))
        assertEquals(floor, costFor(ms = 500))
        assertEquals(floor.copy(passes = 5), costFor(ms = 200))
        assertEquals(floor.copy(passes = 10), costFor(ms = 0))
        assertTrue(chooseCost().passes in 2..10)
    }

    @Test
    fun `a store opens with the right PIN only, typed with any digits`() = onPhone {
        assertTrue(vault.unlocked.value)
        val again = reopen(unlock = false)
        assertFalse(again.unlocked.value)
        assertFails(LOCKED) { again.library.setting("language") ?: again.library.setSetting("language", "bn") }
        val e = assertFails(WRONG_PIN) { again.unlock(BAD_PIN) }
        assertEquals(ErrorFacts(triesLeft = 9, waitMs = 0), e.facts)
        assertFalse(again.unlocked.value)
        again.unlock(" \u09ea\u09ee\u09e8\u09ef\u09e7\u09eb ")
        assertTrue(again.unlocked.value)
    }

    @Test
    fun `the wait after wrong PINs grows, also after the app was closed, and ends in a lock`() = onPhone {
        val waits = listOf(0, 0, 0, 30 * SECOND, MINUTE, 5 * MINUTE, 15 * MINUTE, 30 * MINUTE, 60 * MINUTE)
        for ((i, waitMs) in waits.withIndex()) {
            val e = assertFails(WRONG_PIN) { reopen(unlock = false).unlock(BAD_PIN) }
            assertEquals(ErrorFacts(triesLeft = 9 - i, waitMs = waitMs), e.facts)
            if (waitMs == 0L) continue
            phone.sleep(waitMs - SECOND)
            // Not even the right PIN, and a try that is too early does not count.
            assertEquals(SECOND, assertFails(PIN_WAIT) { vault.unlock(GOOD_PIN) }.facts.waitMs)
            assertEquals(SECOND, assertFails(PIN_WAIT) { reopen() }.facts.waitMs)
            phone.sleep(SECOND)
        }
        assertFails(PIN_LOCKED) { reopen(unlock = false).unlock(BAD_PIN) }
        phone.sleep(YEAR)
        assertFails(PIN_LOCKED) { reopen() }
    }

    @Test
    fun `the right PIN makes the count begin again`() = onPhone {
        repeat(3) { assertFails(WRONG_PIN) { vault.unlock(BAD_PIN) } }
        vault.unlock(GOOD_PIN)
        assertEquals(ErrorFacts(triesLeft = 9, waitMs = 0), assertFails(WRONG_PIN) { vault.unlock(BAD_PIN) }.facts)
    }

    @Test
    fun `setting the clock shortens no wait and makes nobody wait for years`() = onPhone {
        repeat(4) { assertFails(WRONG_PIN) { vault.unlock(BAD_PIN) } }
        for (moved in listOf(YEAR, -3 * YEAR)) {
            phone.setClock(moved)
            assertEquals(30 * SECOND, assertFails(PIN_WAIT) { vault.unlock(GOOD_PIN) }.facts.waitMs)
        }
        phone.sleep(30 * SECOND)
        vault.unlock(GOOD_PIN)
    }

    @Test
    fun `after a restart of the phone its clock counts`() = onPhone {
        repeat(4) { assertFails(WRONG_PIN) { vault.unlock(BAD_PIN) } }
        phone.sleep(10 * SECOND)
        repeat(2) {
            phone.reboot()
            assertEquals(20 * SECOND, assertFails(PIN_WAIT) { reopen() }.facts.waitMs)
        }
        phone.sleep(20 * SECOND)
        reopen()
    }

    @Test
    fun `after a restart with a clock that was set back the wait starts again, once`() = onPhone {
        repeat(4) { assertFails(WRONG_PIN) { vault.unlock(BAD_PIN) } }
        phone.sleep(10 * SECOND)
        phone.setClock(-3 * YEAR)
        phone.reboot()
        assertEquals(30 * SECOND, assertFails(PIN_WAIT) { reopen() }.facts.waitMs)
        phone.sleep(10 * SECOND)
        assertEquals(20 * SECOND, assertFails(PIN_WAIT) { reopen() }.facts.waitMs)
        phone.sleep(20 * SECOND)
        reopen()
    }

    @Test
    fun `tries at the same moment all count`() = onPhone(work = Dispatchers.Default) {
        vault.lock()
        coroutineScope {
            (1..3).map { async { assertFails(WRONG_PIN) { vault.unlock(BAD_PIN) } } }.awaitAll()
        }
        assertEquals(3, row().wrongPins)
    }

    @Test
    fun `cancelling a try does not make it free`() = onPhone(work = Dispatchers.Default) {
        vault.lock()
        coroutineScope {
            val attempt = launch { assertFails(WRONG_PIN) { vault.unlock(BAD_PIN) } }
            while (row().wrongPins == 0 && attempt.isActive) yield()
            attempt.cancelAndJoin()
        }
        assertEquals(1, row().wrongPins)
    }

    @Test
    fun `the PIN can be changed and everything stays`() = onPhone {
        vault.library.setSetting("language", "bn")
        assertFails(PIN_TOO_SHORT) { vault.changePin(GOOD_PIN, "1234") }
        assertFails(PIN_TOO_SIMPLE) { vault.changePin(GOOD_PIN, "222222") }
        val e = assertFails(WRONG_PIN) { vault.changePin(BAD_PIN, "719204") }
        assertEquals(ErrorFacts(triesLeft = 9, waitMs = 0), e.facts)
        vault.changePin(GOOD_PIN, "\u09ed\u09e7\u09ef\u09e8\u09e6\u09ea")
        val again = reopen(unlock = false)
        assertFails(WRONG_PIN) { again.unlock(GOOD_PIN) }
        again.unlock("719204")
        assertFalse(again.pinTooShort())
        assertEquals("bn", again.library.setting("language"))
    }

    @Test
    fun `a longer PIN can be asked for later`() = onPhone {
        assertFalse(vault.pinTooShort())
        vault.putObject("site", "site-1", json("""{"policy":{"pin_min":8}}"""))
        assertTrue(vault.pinTooShort())
        assertFails(PIN_TOO_SHORT) { vault.changePin(GOOD_PIN, "7192046") }
        vault.changePin(GOOD_PIN, "71920468")
        assertFalse(vault.pinTooShort())
    }

    @Test
    fun `it takes the key of this phone as well as the PIN`() = onPhone {
        phone.keys.createFactor(Pins.factorOf(person))
        assertFails(WRONG_PIN) { reopen() }
        phone.keys.delete(Pins.factorOf(person))
        assertFails(KEYS_UNAVAILABLE) { reopen() }
    }

    @Test
    fun `the data key of one person does not open in the row of another`() = onPhone {
        val other = store.addPerson("person-2")
        val theirs = store.registry.person(other)
        store.registry.change(person) { it.with(theirs.wrapping) }
        assertFails(WRONG_PIN) { reopen() }
    }

    @Test
    fun `a fault of the key store costs no try`() = onPhone {
        repeat(3) { assertFails(WRONG_PIN) { vault.unlock(BAD_PIN) } }
        val before = row()
        phone.keys.fault = { throw PhoneFault(PhoneFault.Code.KEYS_UNAVAILABLE) }
        repeat(20) { assertFails(KEYS_UNAVAILABLE) { reopen() } }
        phone.keys.fault = {}
        assertEquals(before.toString(), row().copy(names = before.names).with(before.wrapping).toString())
        reopen()
    }

    /** Nine wrong PINs, and the wait after the last of them is over. */
    private suspend fun Place.useNineTries() {
        repeat(9) {
            assertFails(WRONG_PIN) { vault.unlock(BAD_PIN) }
            phone.sleep(60 * MINUTE)
        }
        assertEquals(9, row().wrongPins)
    }

    private val noKeys = { throw PhoneFault(PhoneFault.Code.KEYS_UNAVAILABLE) }

    @Test
    fun `a tenth try counts before the PIN is checked`() = onPhone {
        useNineTries()
        phone.keys.fault = {
            // Nothing can be written any more, so the try cannot be taken back.
            phone.databases.fault = { error("the app is dead") }
            error("the app is dead")
        }
        assertNotNull(runCatching { vault.unlock(GOOD_PIN) }.exceptionOrNull())
        phone.keys.fault = {}
        assertFails(PIN_LOCKED) { reopen() }
        assertEquals(10, row().wrongPins)
    }

    @Test
    fun `a tenth try is taken back when the phone could not work out the PIN`() = onPhone {
        useNineTries()
        val before = row()
        for (fault in listOf(noKeys, { throw OutOfMemoryError() })) {
            phone.keys.fault = { fault() }
            repeat(3) { assertNotNull(runCatching { reopen() }.exceptionOrNull()) }
            phone.keys.fault = {}
            assertEquals(before.toString(), row().copy(names = before.names).with(before.wrapping).toString())
        }
        reopen()
        assertEquals(0, row().wrongPins)
    }

    /** What becomes of tries at the same moment, of which the first to need the key store cannot be worked out. */
    private suspend fun Place.atOnce(vararg pins: String): List<DeviceError.Code?> {
        vault.lock()
        val isFirst = AtomicBoolean(true)
        phone.keys.fault = {
            if (isFirst.getAndSet(false)) {
                // Long enough for the other one to begin.
                Thread.sleep(200)
                noKeys()
            }
        }
        return coroutineScope {
            pins.map { pin ->
                async {
                    val result = runCatching { store.registry.pins.open(person, pin).destroy() }
                    result.exceptionOrNull()?.let { (it as DeviceError).code }
                }
            }.awaitAll()
        }
    }

    @Test
    fun `of two tries at once only the one counts that was worked out`() = onPhone(work = Dispatchers.Default) {
        for (wrong in 1..4) {
            assertEquals(setOf(KEYS_UNAVAILABLE, WRONG_PIN), atOnce(BAD_PIN, BAD_PIN).toSet())
            assertEquals(wrong, row().wrongPins)
        }
        // Now there is a wait, and a try that is too early does not count.
        assertEquals(setOf(PIN_WAIT), atOnce(BAD_PIN, GOOD_PIN).toSet())
        assertEquals(4, row().wrongPins)
    }

    @Test
    fun `the tenth and another try at once lock the store only when one of them was wrong`() =
        onPhone(work = Dispatchers.Default) {
            useNineTries()
            // The store is not lost because of one that could not be worked out.
            assertEquals(setOf(KEYS_UNAVAILABLE, null), atOnce(GOOD_PIN, GOOD_PIN).toSet())
            assertEquals(0, row().wrongPins)
            useNineTries()
            assertEquals(setOf(KEYS_UNAVAILABLE, PIN_LOCKED), atOnce(BAD_PIN, BAD_PIN).toSet())
            assertEquals(10, row().wrongPins)
            assertFails(PIN_LOCKED) { reopen() }
        }

    /**
     * Somebody types the right PIN, and the key store takes its time. What this returns lets it end: this phone could
     * not work out the PIN.
     */
    private suspend fun Place.slowTry(): suspend () -> Unit {
        val begun = CompletableDeferred<Unit>()
        val end = CountDownLatch(1)
        phone.keys.fault = {
            phone.keys.fault = {}
            begun.complete(Unit)
            end.await()
            noKeys()
        }
        val pins = store.registry.pins
        val slow = test.async { assertFails(KEYS_UNAVAILABLE) { pins.open(person, GOOD_PIN) } }
        begun.await()
        return {
            end.countDown()
            slow.await()
        }
    }

    /** The app has only one [Pins], which lets nobody try meanwhile. The rule does not depend on that. */
    @Test
    fun `the right PIN begins a new count, from which an earlier try is not taken back`() =
        onPhone(work = Dispatchers.Default) {
            val other = Pins(store.registry)
            repeat(4) { assertFails(WRONG_PIN) { other.open(person, BAD_PIN) } }
            phone.sleep(60 * MINUTE)
            val end = slowTry()
            assertEquals(5, row().wrongPins)
            phone.sleep(60 * MINUTE)
            other.open(person, GOOD_PIN).destroy()
            repeat(5) {
                phone.sleep(60 * MINUTE)
                assertFails(WRONG_PIN) { other.open(person, BAD_PIN) }
            }
            end()
            assertEquals(5, row().wrongPins)
            assertEquals(MINUTE, assertFails(PIN_WAIT) { other.open(person, GOOD_PIN) }.facts.waitMs)
        }

    @Test
    fun `a try that comes to nothing is taken back also when the PIN was changed meanwhile`() =
        onPhone(work = Dispatchers.Default) {
            repeat(3) { assertFails(WRONG_PIN) { vault.unlock(BAD_PIN) } }
            val end = CompletableDeferred<suspend () -> Unit>()
            var uses = 0
            // First the old PIN is checked, which begins a new count, and then the new lock is made.
            phone.keys.fault = { if (++uses == 2) end.complete(runBlocking { slowTry() }) }
            vault.changePin(GOOD_PIN, "719204")
            assertEquals(1, row().wrongPins)
            end.await()()
            assertEquals(0, row().wrongPins)
            assertFails(WRONG_PIN) { reopen() }
            vault.unlock("719204")
        }

    @Test
    fun `who joins again while a try is at work begins with a count of their own`() =
        onPhone(work = Dispatchers.Default) {
            suspend fun counts() = store.registry.people().associate { it.id to it.wrongPins }
            repeat(3) { assertFails(WRONG_PIN) { vault.unlock(BAD_PIN) } }
            var end = slowTry()
            // With a new code, next to the store that is there.
            val again = store.addPerson()
            end()
            assertEquals(mapOf(person to 3, again to 0), counts())
            end = slowTry()
            // Taken off this phone, and joined once more.
            store.registry.db.write { Tables.people.delete(it, person) }
            phone.keys.delete(Pins.factorOf(person))
            val last = store.addPerson()
            end()
            assertEquals(mapOf(again to 0, last to 0), counts())
            store.vault(last).unlock(GOOD_PIN)
        }

    @Test
    fun `an app that dies at any step gives no free guess`() = onPhone {
        var answers = 0
        for (step in 1..100) {
            var left = step
            store.restart()
            val vault = store.vault(person)
            phone.databases.fault = { if (--left <= 0) error("the app is dead") }
            val answer = runCatching { vault.unlock(BAD_PIN) }.exceptionOrNull() as? DeviceError
            store.restart()
            if (answer?.code == WRONG_PIN) answers++
            // Whoever has seen the answer has paid for it.
            if (answer != null) assertEquals(1, row().wrongPins)
            if (left > 0) break
            assertTrue("it never ends", step < 100)
            store.registry.change(person) { it.copy(wrongPins = 0) }
        }
        assertEquals(1, answers)
        assertNull(runCatching { reopen() }.exceptionOrNull())
    }
}
