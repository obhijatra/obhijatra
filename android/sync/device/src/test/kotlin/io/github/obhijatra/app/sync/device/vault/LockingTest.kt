// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.core.crypto.MemoryKey
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code.LOCKED
import io.github.obhijatra.app.sync.device.DeviceError.Code.OFFLINE_TOO_LONG
import io.github.obhijatra.app.sync.device.DeviceError.Code.PIN_LOCKED
import io.github.obhijatra.app.sync.device.DeviceError.Code.STORAGE_FULL
import io.github.obhijatra.app.sync.device.DeviceError.Code.WRONG_PIN
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.delay
import kotlinx.coroutines.joinAll
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

private const val SECOND = 1000L
private const val MINUTE = 60 * SECOND
private const val DAY = 24 * 60 * MINUTE

@OptIn(ExperimentalCoroutinesApi::class)
class LockingTest {
    @Test
    fun `open forms save before the store locks, and then the keys are forgotten`() = onPhone {
        vault.addForm()
        val id = vault.newDraft()
        val answers = Answers("<data><name>Karim</name></data>", "Karim")
        vault.beforeLock { vault.records.save(id, answers) }
        vault.beforeLock { error("this form is broken") }
        vault.beforeLock { error("this one was closed before") }.close()
        vault.lock()
        assertFalse(vault.unlocked.value)
        assertFails(LOCKED) { vault.records.open(id) }
        assertFails(LOCKED) { vault.records.save(id, answers) }
        assertEquals("Karim", reopen().records.open(id).answers.title)
    }

    @Test
    fun `locking destroys the keys and drops what was decrypted`() = onPhone {
        val c = VaultContext(person, TestStore.APP, phone, Dispatchers.Unconfined)
        val opened = Opened(MemoryKey.random(), MemoryKey.random())
        c.open(opened)
        opened.fileIds["a"] = "b"
        assertTrue(c.unlocked.value)
        assertTrue(c.open(null))
        assertEquals(listOf(true, true), listOf(opened.data, opened.index).map { it.isDestroyed })
        assertTrue(opened.fileIds.isEmpty())
        assertFails(LOCKED) { c.opened() }
        assertFalse(c.open(null))
    }

    @Test
    fun `a form that does not save holds the lock up for five seconds at most`() = onPhone {
        vault.beforeLock { awaitCancellation() }
        val start = phone.elapsed()
        vault.lock()
        assertFalse(vault.unlocked.value)
        assertEquals(5 * SECOND, phone.elapsed() - start)
    }

    @Test
    fun `cancelling the caller does not leave the store open`() = onPhone {
        vault.beforeLock { delay(SECOND) }
        val locking = test.launch { vault.lock() }
        test.runCurrent()
        assertTrue(vault.unlocked.value)
        locking.cancelAndJoin()
        assertFalse(vault.unlocked.value)
    }

    @Test
    fun `locking at any moment gives LOCKED and nothing half done`() = onPhone(work = Dispatchers.Default) {
        vault.addForm()
        val id = vault.newDraft()
        repeat(40) { round ->
            val writers = (1..4).map { n ->
                test.launch(Dispatchers.Default) {
                    try {
                        vault.records.save(id, Answers("<data>$round</data>", "Rahima $n"))
                        vault.addFile(id, "$n.jpg", madeUp(1000))
                        vault.records.open(id)
                    } catch (e: DeviceError) {
                        assertEquals(LOCKED, e.code)
                    }
                }
            }
            vault.lockNow()
            writers.joinAll()
            vault.unlock(GOOD_PIN)
            for (file in vault.files.list(id)) assertEquals(1000, vault.contentOf(file.id).size)
        }
        assertEquals(1, vault.records.list(RecordSummary.State.DRAFT).size)
    }

    @Test
    fun `one person's lock leaves the other's store open`() = onPhone {
        val other = store.vault(store.addPerson("person-2"))
        other.unlock(GOOD_PIN)
        vault.addForm()
        vault.lock()
        assertEquals(listOf(false, true), listOf(vault, other).map { it.unlocked.value })
        other.library.setSetting("a", "b")
        assertEquals(null, other.library.form("form-1"))
    }

    @Test
    fun `a store opens on a full disk`() = onPhone {
        vault.library.setSetting("language", "bn")
        vault.lock()
        // The count of tries has to be written, but nothing else must keep the person out.
        phone.databases.fault = { sql ->
            if (sql.startsWith("DELETE") || " INTO settings" in sql) throw PhoneFault(PhoneFault.Code.STORAGE_FULL)
        }
        vault.unlock(GOOD_PIN)
        assertEquals("bn", vault.library.setting("language"))
    }

    @Test
    fun `a new PIN counts although its length could not be noted`() = onPhone {
        val before = phone.databases.fault
        phone.databases.fault = { if (" INTO settings" in it) throw PhoneFault(PhoneFault.Code.STORAGE_FULL) }
        vault.changePin(GOOD_PIN, "7192046")
        phone.databases.fault = before
        vault.lock()
        assertFails(WRONG_PIN) { vault.unlock(GOOD_PIN) }
        vault.unlock("7192046")
    }

    @Test
    fun `somebody without a connection for too long has to reach the server first`() = onPhone {
        vault.db.write { Meta.rules.put(it, Rules(wifiOnly = false, maxOfflineDays = 7)) }
        vault.heard()
        phone.sleep(7 * DAY)
        reopen()
        phone.sleep(1)
        assertTrue(vault.offlineTooLong())
        // Without looking at the PIN.
        assertFails(OFFLINE_TOO_LONG) { reopen(unlock = false).unlock(BAD_PIN) }
        assertEquals(0, row().wrongPins)
        vault.heard()
        assertFails(WRONG_PIN) { vault.unlock(BAD_PIN) }
        vault.unlock(GOOD_PIN)

        // News would not help a store that is locked for good.
        store.registry.change(person) { it.copy(wrongPins = MOST_WRONG_PINS) }
        phone.sleep(8 * DAY)
        assertFails(PIN_LOCKED) { reopen() }
    }

    // ---- After a time without use ----

    private suspend fun Place.autoLock(work: suspend (AutoLock) -> Unit) {
        val lock = AutoLock(vault)
        val running = test.launch { lock.run() }
        test.runCurrent()
        work(lock)
        running.cancel()
    }

    private fun Place.pass(ms: Long) {
        test.advanceTimeBy(ms)
        test.runCurrent()
    }

    @Test
    fun `the store locks after the time the administrator chose, also when that changes`() = onPhone {
        vault.putObject("site", "site-1", json("""{"policy":{"lock_after_s":60}}"""))
        autoLock {
            pass(59 * SECOND)
            assertTrue(vault.unlocked.value)
            pass(SECOND)
            assertFalse(vault.unlocked.value)
            vault.unlock(GOOD_PIN)
            pass(40 * SECOND)
            vault.putObject("site", "site-1", json("""{"policy":{"lock_after_s":30}}"""))
            vault.changed(Topic.SETTINGS)
            pass(0)
            assertFalse(vault.unlocked.value)
        }
    }

    @Test
    fun `it locks after 15 minutes when nothing else is known, and not while someone is there`() = onPhone {
        autoLock { lock ->
            repeat(6) {
                pass(10 * MINUTE)
                lock.used()
            }
            assertTrue(vault.unlocked.value)
            pass(14 * MINUTE)
            assertTrue(vault.unlocked.value)
            pass(MINUTE)
            assertFalse(vault.unlocked.value)
            // The next one has the whole time again.
            pass(60 * MINUTE)
            vault.unlock(GOOD_PIN)
            pass(14 * MINUTE)
            assertTrue(vault.unlocked.value)
            pass(MINUTE)
            assertFalse(vault.unlocked.value)
        }
    }

    @Test
    fun `it locks at once when the phone wakes up or the app comes back after a long time`() = onPhone {
        val ways = listOf<(AutoLock) -> Unit>(AutoLock::cameBack, AutoLock::used)
        for (way in ways) {
            vault.unlock(GOOD_PIN)
            autoLock { lock ->
                phone.sleep(14 * MINUTE)
                way(lock)
                test.runCurrent()
                assertTrue(vault.unlocked.value)
                phone.sleep(16 * MINUTE)
                assertTrue(vault.unlocked.value)
                way(lock)
                test.runCurrent()
                assertFalse(vault.unlocked.value)
            }
        }
    }

    @Test
    fun `setting the clock back does not keep the store open`() = onPhone {
        autoLock { lock ->
            phone.sleep(16 * MINUTE)
            phone.setClock(-DAY)
            lock.cameBack()
            test.runCurrent()
            assertFalse(vault.unlocked.value)
        }
    }
}
