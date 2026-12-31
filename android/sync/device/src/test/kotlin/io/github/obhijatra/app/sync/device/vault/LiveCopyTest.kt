// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.sync.device.DeviceError.Code.LOCKED
import io.github.obhijatra.app.sync.device.DeviceError.Code.NOT_FOUND
import io.github.obhijatra.app.sync.device.DeviceError.Code.STORAGE_FULL
import io.github.obhijatra.app.sync.device.phone.Database
import io.github.obhijatra.app.sync.device.phone.Databases
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import io.github.obhijatra.app.sync.device.phone.Writer
import kotlin.time.Duration.Companion.minutes
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withContext
import org.junit.Assert.assertEquals
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test

/** What is in memory never says anything else than the database, whatever happens to a transaction. */
class LiveCopyTest {
    private fun row(id: String, state: RecordState = RecordState.DRAFT, reason: String = "") = RecordRow(
        id = id,
        state = state,
        form = "form-1",
        version = "form-1-v1",
        instance = "uuid:$id",
        createdAt = 1,
        updatedAt = 1,
        reason = reason,
        group = id,
        box = ByteArray(8)
    )

    /** All records of a store by their IDs, with the reason that is noted there. */
    private fun copyOf(store: Store, meanwhile: () -> Unit = {}) = LiveCopy(
        store,
        setOf(Tables.records),
        read = { tx -> Tables.records.all(tx) },
        make = { rows -> Snapshot<String>().with(rows.associate { it.id to it.reason }).also { meanwhile() } },
        change = { old, edits -> old.with(edits.of(Tables.records).mapValues { (_, row) -> row?.reason }) }
    ).also(store::follow)

    private suspend fun Store.stored() = read { tx -> Tables.records.all(tx).associate { it.id to it.reason } }

    private suspend fun Store.put(vararg rows: RecordRow) = write { tx -> rows.forEach { Tables.records.put(tx, it) } }

    private fun onStore(test: suspend Place.(Store, LiveCopy<*, Snapshot<String>>) -> Unit) =
        onPhone { test(vault.db, copyOf(vault.db)) }

    @Test
    fun `it hears what is stored, and reads nothing again`() = onStore { db, copy ->
        db.put(row("a", reason = "1"), row("b", reason = "2"))
        assertEquals(mapOf("a" to "1", "b" to "2"), copy.now())
        db.write { tx ->
            Tables.records.put(tx, row("a", reason = "lost"))
            Tables.records.put(tx, row("a", reason = "3"))
            Tables.records.delete(tx, "b")
            Tables.records.put(tx, row("c"))
            Tables.bodies.put(tx, BodyRow("c", ByteArray(8)))
        }
        val before = phone.databases.rowsRead
        assertEquals(mapOf("a" to "3", "c" to ""), copy.now())
        assertSame(copy.now(), copy.now())
        assertEquals(before, phone.databases.rowsRead)
        assertEquals(db.stored(), copy.now())
    }

    @Test
    fun `what was not stored is not heard of`() = onStore { db, copy ->
        db.put(row("a", reason = "1"))
        copy.now()
        val e = runCatching {
            db.write { tx ->
                Tables.records.put(tx, row("a", reason = "2"))
                error("on second thoughts")
            }
        }
        assertTrue(e.isFailure)
        assertEquals(mapOf("a" to "1"), copy.now())
        // The last step fails, when all changes have been made.
        phone.databases.fault = { if (it == "COMMIT") throw PhoneFault(PhoneFault.Code.STORAGE_FULL) }
        assertFails(STORAGE_FULL) { db.put(row("a", reason = "3"), row("b")) }
        phone.databases.fault = {}
        assertEquals(mapOf("a" to "1"), copy.now())
        db.put(row("b"))
        assertEquals(mapOf("a" to "1", "b" to ""), copy.now())
    }

    /** A disk that stores a transaction and then says that it has not. */
    private class Doubtful(private val real: Databases) : Databases by real {
        var isLying = false

        override fun open(name: String): Database {
            val database = real.open(name)
            return object : Database by database {
                override suspend fun <T> write(work: (Writer) -> T): T =
                    database.write(work).also { if (isLying) throw PhoneFault(PhoneFault.Code.STORAGE_FULL) }
            }
        }
    }

    @Test
    fun `after a transaction of which nobody knows how it ended, everything is read again`() = onPhone {
        val disk = Doubtful(phone.databases)
        val db = openVaultStore(disk, "somebody")
        val copy = copyOf(db)
        db.put(row("a", reason = "1"))
        copy.now()
        disk.isLying = true
        assertTrue(runCatching { db.put(row("a", reason = "2")) }.isFailure)
        disk.isLying = false
        assertEquals(mapOf("a" to "2"), copy.now())
        assertEquals(db.stored(), copy.now())
    }

    @Test
    fun `rows that were deleted without looking are gone here too`() = onStore { db, copy ->
        db.put(row("a"), row("b"))
        copy.now()
        db.write { Tables.records.clear(it) }
        assertEquals(emptyMap<String, String>(), copy.now())
        vault.addForm()
        val objects = LiveCopy(
            db,
            setOf(Tables.objects),
            read = { tx -> Tables.objects.all(tx) },
            make = { rows -> Snapshot<Long>().with(rows.associate { it.id to it.generation }) },
            change = { old, edits ->
                old.with(edits.of(Tables.objects).entries.associate { (k, v) -> k to v?.generation })
            }
        ).also(db::follow)
        assertEquals(setOf("form-1"), objects.now().keys)
        db.write { Tables.objects.deleteBelow(it, "generation", Long.MAX_VALUE) }
        assertEquals(emptyMap<String, Long>(), objects.now())
    }

    @Test
    fun `what happens while it is being made counts as well`() = onStore { db, _ ->
        db.put(row("a"), row("b"))
        val work = ArrayDeque<(Writer) -> Unit>()
        val copy = copyOf(db) { work.removeFirstOrNull()?.let { runBlocking { db.write(it) } } }
        work += { tx -> Tables.records.delete(tx, "a") }
        assertEquals(setOf("a", "b"), copy.now().keys)
        assertEquals(setOf("b"), copy.now().keys)
        copy.forget()
        // Of this nobody hears which rows are gone, so what was just made is of no use.
        work += { tx -> Tables.records.clear(tx) }
        assertEquals(emptySet<String>(), copy.now().keys)
    }

    @Test
    fun `it does not remember for ever what nobody asks for`() = onStore { db, copy ->
        copy.now()
        for (n in 0..2100) db.put(row("${n % 2050}", reason = "$n"))
        val before = phone.databases.rowsRead
        assertEquals(2050, copy.now().size)
        assertEquals(2050, phone.databases.rowsRead - before)
        assertEquals(db.stored(), copy.now())
    }

    @Test
    fun `whoever is cancelled in a transaction does not leave it half known`() = onPhone(work = Dispatchers.IO) {
        val copy = copyOf(vault.db)
        copy.now()
        coroutineScope {
            repeat(50) { n ->
                val writing = launch(Dispatchers.IO) { vault.db.put(row("$n")) }
                if (n % 2 == 0) Thread.yield()
                writing.cancelAndJoin()
                assertEquals(vault.db.stored(), copy.now())
            }
        }
        // One that was cancelled before it began does nothing.
        val late = test.async(start = CoroutineStart.LAZY) { vault.db.put(row("late")) }
        late.cancelAndJoin()
        assertTrue("late" !in copy.now())
    }

    @Test
    fun `many at a time see what they have stored themselves, and at the end the same`() =
        onPhone(2.minutes, Dispatchers.IO) {
            val db = vault.db
            val copy = copyOf(db)
            withContext(Dispatchers.IO) {
                List(8) { who ->
                    async {
                        for (n in 0..150) {
                            val id = "$who-${n % 7}"
                            db.put(row(id, reason = "$n"), row("shared", reason = "$who-$n"))
                            assertEquals("$n", copy.now()[id])
                            if (n % 10 == who) copy.forget()
                            if (n % 5 == 0) {
                                db.write { Tables.records.delete(it, id) }
                                assertTrue(id !in copy.now())
                            }
                        }
                    }
                }.awaitAll()
            }
            assertEquals(db.stored(), copy.now())
        }

    // ---- What the vault keeps ----

    @Test
    fun `locking takes away what was decrypted, also for whoever is asking at that moment`() = onPhone {
        suspend fun lockWhileReading() {
            vault.trim()
            // This is known while it is locked, too, so it does not count here.
            vault.ledger()
            phone.databases.fault = { sql -> if ("FROM records" in sql) vault.lockNow() }
            assertFails(LOCKED) { vault.records.list(RecordSummary.State.DRAFT) }
            phone.databases.fault = {}
        }
        // Also when there is nothing to decrypt.
        lockWhileReading()
        vault.unlock(GOOD_PIN)
        vault.addForm()
        val id = vault.newDraft()
        assertEquals(id, vault.records.open(id).summary.id)
        lockWhileReading()
        assertFails(LOCKED) { vault.records.list(RecordSummary.State.DRAFT) }
        assertFails(LOCKED) { vault.changes.all() }
        // How sending stands is known all the same.
        assertEquals(1, vault.ledger().drafts)
        vault.unlock(GOOD_PIN)
        assertEquals(listOf(id), vault.records.list(RecordSummary.State.DRAFT).map { it.id })
    }

    @Test
    fun `letting go of memory changes nothing but the next question`() = onPhone {
        vault.addForm()
        val id = vault.newDraft()
        vault.finish(id)
        vault.newDraft()
        val states = RecordSummary.State.entries.toTypedArray()
        val before = vault.records.list(*states)
        val rows = phone.databases.rowsRead
        assertEquals(before, vault.records.list(*states))
        val warm = phone.databases.rowsRead - rows
        vault.trim()
        assertEquals(before, vault.records.list(*states))
        assertTrue(phone.databases.rowsRead - rows - warm > warm)
        assertEquals(listOf(1, 1), vault.ledger().run { listOf(drafts, unsent) })
    }

    @Test
    fun `nothing is known of a store that is gone`() = onPhone {
        vault.addForm()
        vault.newDraft()
        assertEquals(1, vault.ledger().drafts)
        vault.db.destroy()
        assertFails(NOT_FOUND) { vault.ledger() }
        assertFails(NOT_FOUND) { vault.records.list(RecordSummary.State.DRAFT) }
    }
}
