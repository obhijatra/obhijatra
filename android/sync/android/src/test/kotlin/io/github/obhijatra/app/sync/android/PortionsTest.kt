// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.android

import android.database.Cursor
import android.database.sqlite.SQLiteCursor
import android.database.sqlite.SQLiteDatabase
import android.database.sqlite.SQLiteProgram
import androidx.test.ext.junit.runners.AndroidJUnit4
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.annotation.Config

/** On Android's own SQLite, which understands the same questions as SQLCipher. */
@RunWith(AndroidJUnit4::class)
@Config(sdk = [36])
class PortionsTest {
    private val db = SQLiteDatabase.create(null)

    /** How many rows each question fetched, those for sizes only left out. */
    private val fetched = mutableListOf<Int>()

    @After
    fun tearDown() = db.close()

    private fun query(sql: String, args: List<Any?>): Cursor {
        val cursor = db.rawQueryWithFactory({ _, driver, table, query ->
            args.forEachIndexed { i, value -> query.bind(i + 1, value) }
            SQLiteCursor(driver, table, query)
        }, sql, null, "")
        if (sql.startsWith("SELECT * FROM (")) fetched += cursor.count
        return cursor
    }

    private fun SQLiteProgram.bind(at: Int, value: Any?) = when (value) {
        null -> bindNull(at)
        is Number -> bindLong(at, value.toLong())
        else -> bindString(at, value.toString())
    }

    private fun Cursor.values() =
        List(columnCount) { if (getType(it) == Cursor.FIELD_TYPE_BLOB) getBlob(it).size else getString(it) }

    private fun assertSameAsAtOnce(sql: String, vararg args: Any?) {
        val atOnce =
            query(sql, args.asList()).use { cursor -> buildList { while (cursor.moveToNext()) add(cursor.values()) } }
        val seen = mutableListOf<List<Any?>>()
        Portions(sql, args.asList(), ::query).forEach { seen.add(it.values()) }
        assertEquals(atOnce, seen)
    }

    private fun fill(count: Int, size: (Int) -> Int) {
        db.execSQL("CREATE TABLE t (id INTEGER PRIMARY KEY, word TEXT, data BLOB)")
        db.beginTransaction()
        for (n in 0 until count) {
            db.execSQL(
                "INSERT INTO t VALUES (?, ?, zeroblob(?))",
                arrayOf<Any?>(n, "word ${n % 7}".takeIf { n % 5 > 0 }, size(n))
            )
        }
        db.setTransactionSuccessful()
        db.endTransaction()
    }

    @Test
    fun theRowsAreTheSameAsAtOnceAndInTheSameOrder() {
        fill(3000) { 100 + it % 13 }
        assertSameAsAtOnce("SELECT id, word, data FROM t")
        assertSameAsAtOnce("SELECT id, id, word FROM t ORDER BY word DESC, id")
        assertSameAsAtOnce("SELECT word, count(*) FROM t WHERE id > ? GROUP BY word ORDER BY 2, 1", 12)
        assertSameAsAtOnce(
            "SELECT id FROM t WHERE word = ? UNION ALL SELECT -id FROM t ORDER BY 1 LIMIT 2500",
            "word 3"
        )
        assertSameAsAtOnce("\n  with w AS (SELECT id FROM t) SELECT id FROM w ORDER BY id LIMIT ? OFFSET 3", 400)
        assertSameAsAtOnce("SELECT NULL, '', x'' FROM t")
        assertSameAsAtOnce("SELECT id FROM t WHERE id < 0")
        assertSameAsAtOnce("PRAGMA table_info(t)")
    }

    @Test
    fun piecesOfAFileComeOneByOne() {
        fill(12) { 1024 * 1024 + 28 }
        Portions("SELECT data FROM t WHERE id >= ? ORDER BY id", listOf(0), ::query).forEach { true }
        assertEquals(List(12) { 1 }, fetched)
    }

    @Test
    fun smallRowsComeTogetherAndLargeOnesAmongThemDoNot() {
        fill(5000) { if (it in 4000..4009) 1024 * 1024 else 200 }
        Portions("SELECT id, data FROM t ORDER BY id", emptyList(), ::query).forEach { true }
        assertEquals(5000, fetched.sum())
        assertTrue("${fetched.size} portions", fetched.size < 40)
        assertTrue("${fetched.max()} rows", fetched.max() > 1000)
    }

    @Test
    fun nothingIsFetchedAfterTheLastRowThatWasWanted() {
        fill(100) { 1024 * 1024 }
        var rows = 0
        Portions("SELECT data FROM t", emptyList(), ::query).forEach { ++rows < 3 }
        assertEquals(3, rows)
        assertEquals(3, fetched.size)
    }

    @Test
    fun aPortionHoldsWhatFitsAndAtLeastOneRow() {
        assertEquals(0, Portions.fitting(emptyList()))
        assertEquals(1, Portions.fitting(listOf(Portions.PORTION * 5, 1)))
        assertEquals(1, Portions.fitting(listOf(1, Portions.PORTION)))
        assertEquals(2, Portions.fitting(listOf(1, 1)))
        assertEquals(2, Portions.fitting(listOf(Portions.PORTION / 3, Portions.PORTION / 3, Portions.PORTION / 3)))
    }
}
