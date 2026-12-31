// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.phone

import java.io.IOException
import java.util.concurrent.atomic.AtomicInteger
import kotlin.random.Random
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * What every [Databases] must do. It runs on the PC's SQLite and, on an emulator, on the encrypted
 * database of the phone, so that the layers above may trust tests that ran on a PC.
 */
abstract class DatabaseContract {
    /** A new object over the same files each time, as after a restart of the app. */
    protected abstract fun databases(): Databases

    @Test
    fun valuesOfEveryTypeComeBackAsTheyWere() = runBlocking<Unit> {
        val db = databases().open(NAME)
        val bytes = byteArrayOf(0, 1, -1, 127, -128)
        db.write {
            it.execute("CREATE TABLE t (id INTEGER PRIMARY KEY, a, b, c, d, e, f, g)")
            val sql = "INSERT INTO t VALUES (?, ?, ?, ?, ?, ?, ?, ?)"
            assertEquals(1, it.execute(sql, 1, Long.MIN_VALUE, Int.MAX_VALUE, 0.1, WORDS, bytes, true, null))
            assertEquals(1, it.execute(sql, 2, Long.MAX_VALUE, 0, -1.5e300, "", ByteArray(0), false, null))
        }
        val rows = db.read { reader ->
            reader.query("SELECT a, b, c, d, e, f, g FROM t ORDER BY id") {
                assertTrue(it.isNull(6))
                assertFalse(it.isNull(3))
                assertFalse(it.isNull(4))
                listOf(it.long(0), it.long(1), it.double(2), it.text(3), it.blob(4).toList(), it.long(5))
            }
        }
        val first = listOf(Long.MIN_VALUE, Int.MAX_VALUE.toLong(), 0.1, WORDS, bytes.toList(), 1L)
        assertEquals(listOf(first, listOf(Long.MAX_VALUE, 0L, -1.5e300, "", emptyList<Byte>(), 0L)), rows)
    }

    @Test
    fun argumentsOfAQueryCountAsWhatTheyAre() = runBlocking<Unit> {
        val db = databases().open(NAME)
        db.write {
            it.execute("CREATE TABLE t (n INTEGER, w TEXT, b BLOB)")
            it.execute("INSERT INTO t VALUES (?, ?, ?)", 7, "7", byteArrayOf(7))
        }
        db.read {
            assertEquals(1, it.query("SELECT 1 FROM t WHERE n = ? AND w = ?", 7L, "7") {}.size)
            assertEquals(1, it.query("SELECT 1 FROM t WHERE b = ?", byteArrayOf(7)) {}.size)
            assertEquals(1, it.query("SELECT 1 WHERE ? IS NULL AND ? = 1", null, true) {}.size)
            assertEquals(0, it.query("SELECT 1 FROM t WHERE b = ?", "7") {}.size)
        }
    }

    @Test
    fun aPieceOfAFileComesBackUnchanged() = runBlocking<Unit> {
        val db = databases().open(NAME)
        val piece = Random(1).nextBytes(MIB + 28)
        db.write {
            it.execute("CREATE TABLE pieces (n INTEGER PRIMARY KEY, data BLOB)")
            it.execute("INSERT INTO pieces VALUES (0, ?)", piece)
        }
        assertArrayEquals(piece, db.read { it.query("SELECT data FROM pieces") { row -> row.blob(0) } }.single())
    }

    @Test
    fun aLongFileIsReadPieceByPieceInOrder() = runBlocking<Unit> {
        val db = databases().open(NAME)

        fun piece(n: Int) = Random(n).nextBytes(if (n == LAST_PIECE) 5 else MIB)
        db.write { it.execute("CREATE TABLE pieces (file TEXT, n INTEGER, data BLOB, PRIMARY KEY (file, n))") }
        for (n in 0..LAST_PIECE) db.write { it.execute("INSERT INTO pieces VALUES ('f', ?, ?)", n, piece(n)) }
        var next = 0
        db.read { reader ->
            reader.scan("SELECT n, data FROM pieces WHERE file = ? ORDER BY n", "f") {
                assertEquals(next.toLong(), it.long(0))
                assertArrayEquals(piece(next), it.blob(1))
                next++
                true
            }
        }
        assertEquals(LAST_PIECE + 1, next)
    }

    @Test
    fun aScanGivesEveryRowOnceWhateverTheirSizes() = runBlocking<Unit> {
        val db = databases().open(NAME)

        // Small rows for a long while, then a few large ones, then small ones again.
        fun size(n: Int) = if (n in 4000..4010) 700_000 else n % 90
        db.write {
            it.execute("CREATE TABLE t (id INTEGER PRIMARY KEY, data BLOB)")
            for (n in 0 until MANY) it.execute("INSERT INTO t VALUES (?, ?)", n, ByteArray(size(n)))
        }
        val seen = mutableListOf<Int>()
        db.read { reader ->
            reader.scan("SELECT id, data FROM t ORDER BY id DESC") {
                assertEquals(size(it.long(0).toInt()), it.blob(1).size)
                seen.add(it.long(0).toInt())
            }
        }
        assertEquals((MANY - 1 downTo 0).toList(), seen)
        assertEquals(seen, db.read { it.query("SELECT id FROM t ORDER BY id DESC") { row -> row.long(0).toInt() } })
    }

    @Test
    fun aScanStopsWhenItIsToldTo() = runBlocking<Unit> {
        val db = numbers(databases(), 100)
        val seen = mutableListOf<Long>()
        db.read { reader ->
            reader.scan("SELECT n FROM t ORDER BY n") {
                seen += it.long(0)
                seen.size < 3
            }
            reader.scan("SELECT n FROM t WHERE n > 1000") { error("There is no such row") }
        }
        assertEquals(listOf(0L, 1L, 2L), seen)
    }

    @Test
    fun aScanMayAskFurtherQuestions() = runBlocking<Unit> {
        val db = numbers(databases(), 40)
        val sums = mutableListOf<Long>()
        db.read { reader ->
            reader.scan("SELECT n FROM t WHERE n < 3 ORDER BY n") { row ->
                val upTo = row.long(0)
                reader.scan("SELECT sum(n) FROM t WHERE n <= ?", upTo) { sums.add(it.long(0)) }
                sums.last() == reader.query("SELECT sum(n) FROM t WHERE n <= ?", upTo) { it.long(0) }.single()
            }
        }
        assertEquals(listOf(0L, 1L, 3L), sums)
    }

    /** SQLite leaves open what a query sees of a change made while it runs, so nobody may rely on it. */
    @Test
    fun nothingCanBeWrittenWhileAScanIsUnderWay() = runBlocking<Unit> {
        val db = numbers(databases(), 3)
        db.write { writer ->
            writer.scan("SELECT n FROM t") {
                assertThrows(IllegalStateException::class.java) { writer.execute("DELETE FROM t") }
                false
            }
            assertEquals(3, writer.execute("DELETE FROM t"))
        }
    }

    @Test
    fun everythingIsStoredOrNothing() = runBlocking<Unit> {
        val db = numbers(databases(), 2)
        val fault = assertThrows(IOException::class.java) {
            runBlocking {
                db.write<Unit> {
                    it.execute("INSERT INTO t VALUES (2)")
                    it.execute("CREATE TABLE u (n INTEGER)")
                    it.execute("DELETE FROM t WHERE n = 0")
                    throw IOException("made up")
                }
            }
        }
        assertEquals("made up", fault.message)
        assertEquals(listOf(0L, 1L), stored(db))
        assertEquals(1, db.read { it.query("SELECT name FROM sqlite_master WHERE type = 'table'") {} }.size)
        db.write { it.execute("INSERT INTO t VALUES (5)") }
        assertEquals(listOf(0L, 1L, 5L), stored(databases().open(NAME).also { db.close() }))
    }

    @Test
    fun aRefusedStatementAloneDoesNotUndoTheRest() = runBlocking<Unit> {
        val db = databases().open(NAME)
        db.write {
            it.execute("CREATE TABLE t (n INTEGER PRIMARY KEY)")
            it.execute("INSERT INTO t VALUES (1)")
            assertThrows(Exception::class.java) { it.execute("INSERT INTO t VALUES (1)") }
            it.execute("INSERT INTO t VALUES (2)")
        }
        assertEquals(listOf(1L, 2L), stored(db))
    }

    @Test
    fun aRowMustNotPointToNothing() = runBlocking<Unit> {
        val db = databases().open(NAME)
        db.write {
            it.execute("CREATE TABLE a (id INTEGER PRIMARY KEY)")
            it.execute("CREATE TABLE b (a INTEGER NOT NULL REFERENCES a ON DELETE CASCADE)")
            it.execute("INSERT INTO a VALUES (1)")
            it.execute("INSERT INTO b VALUES (1)")
            assertThrows(Exception::class.java) { it.execute("INSERT INTO b VALUES (2)") }
            it.execute("DELETE FROM a")
            assertEquals(0L, it.query("SELECT count(*) FROM b") { row -> row.long(0) }.single())
        }
    }

    @Test
    fun aTransactionThatHasEndedCannotBeUsed() = runBlocking<Unit> {
        val db = numbers(databases(), 1)
        val old = db.write { it }
        assertThrows(IllegalStateException::class.java) { old.execute("DELETE FROM t") }
        assertThrows(IllegalStateException::class.java) { old.query("SELECT n FROM t") {} }
        assertThrows(IllegalStateException::class.java) { old.scan("SELECT n FROM t") { true } }
        assertEquals(listOf(0L), stored(db))
    }

    @Test
    fun callersAtTheSameTimeWaitForEachOther() = runBlocking<Unit> {
        val db = numbers(databases(), 1)
        val inside = AtomicInteger()
        coroutineScope {
            repeat(8) {
                launch(Dispatchers.Default) {
                    repeat(25) {
                        db.write {
                            assertEquals(1, inside.incrementAndGet())
                            val n = it.query("SELECT n FROM t") { row -> row.long(0) }.single()
                            it.execute("UPDATE t SET n = ?", n + 1)
                            inside.decrementAndGet()
                        }
                        db.read { it.query("SELECT n FROM t") {} }
                    }
                }
            }
        }
        assertEquals(listOf(200L), stored(db))
    }

    @Test
    fun theVersionOfTheLayoutIsKept() = runBlocking<Unit> {
        val first = databases()
        val version: (Reader) -> Long = { it.query("PRAGMA user_version") { row -> row.long(0) }.single() }
        assertEquals(0L, first.open(NAME).read(version))
        first.open(NAME).write { it.execute("PRAGMA user_version = 3") }
        first.open(NAME).close()
        assertEquals(3L, databases().open(NAME).read(version))
    }

    @Test
    fun dataIsThereAfterClosingAndAfterARestart() = runBlocking<Unit> {
        val first = databases()
        val db = numbers(first, 3)
        assertSame(db, first.open(NAME))
        db.close()
        assertThrows(Exception::class.java) { runBlocking { stored(db) } }
        assertEquals(listOf(0L, 1L, 2L), stored(first.open(NAME)))
        first.open(NAME).close()
        assertEquals(listOf(0L, 1L, 2L), stored(databases().open(NAME)))
    }

    @Test
    fun databasesHaveNamesAndNothingInCommon() = runBlocking<Unit> {
        val all = databases()
        assertEquals(emptySet<String>(), all.names())
        numbers(all, 1)
        numbers(all, 2, "vault-b_2.X")
        assertEquals(setOf(NAME, "vault-b_2.X"), all.names())
        assertEquals(setOf(NAME, "vault-b_2.X"), databases().names())
        assertEquals(listOf(0L), stored(all.open(NAME)))
        assertEquals(listOf(0L, 1L), stored(all.open("vault-b_2.X")))
    }

    @Test
    fun aDeletedDatabaseIsGone() = runBlocking<Unit> {
        val all = databases()
        numbers(all, 3)
        numbers(all, 1, "other")
        all.delete(NAME)
        all.delete("never there")
        assertEquals(setOf("other"), all.names())
        val tables = all.open(NAME).read { it.query("SELECT name FROM sqlite_master") {} }
        assertEquals(0, tables.size)
        assertEquals(listOf(0L), stored(all.open("other")))
    }

    private suspend fun numbers(all: Databases, count: Int, name: String = NAME): Database = all.open(name).also { db ->
        db.write {
            it.execute("CREATE TABLE t (n INTEGER)")
            for (n in 0 until count) it.execute("INSERT INTO t VALUES (?)", n)
        }
    }

    private suspend fun stored(db: Database): List<Long> =
        db.read { it.query("SELECT n FROM t ORDER BY n") { row -> row.long(0) } }

    private companion object {
        const val NAME = "vault-a"
        const val MIB = 1024 * 1024
        const val LAST_PIECE = 9
        const val MANY = 6000

        /** Bangla with joined letters, a character beyond the first plane, quotes and a line break. */
        const val WORDS = "উত্তর: \"হ্যাঁ\" \uD83C\uDF3E ' \n?"
    }
}
