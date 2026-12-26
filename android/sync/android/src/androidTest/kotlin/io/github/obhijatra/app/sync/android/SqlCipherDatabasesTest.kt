// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.android

import android.database.sqlite.SQLiteConstraintException
import android.os.Debug
import androidx.test.core.app.ApplicationProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import io.github.obhijatra.app.sync.device.phone.Database
import io.github.obhijatra.app.sync.device.phone.DatabaseContract
import io.github.obhijatra.app.sync.device.phone.Databases
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import java.io.File
import kotlin.random.Random
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class SqlCipherDatabasesTest : DatabaseContract() {
    private val files = ApplicationProvider.getApplicationContext<android.content.Context>().noBackupFilesDir
    private val folder = File(files, "test-databases")
    private val copy = File(files, "test-copy")
    private val entries = KeyStoreEntries("test.databases.")
    private val wrap = KeyStoreWrap(entries)

    private fun databases(folder: File, wrap: KeyWrap = this.wrap) =
        SqlCipherDatabases(folder, wrap) { files.usableSpace }

    override fun databases(): Databases = databases(folder)

    @Before
    @After
    fun clear() {
        folder.deleteRecursively()
        copy.deleteRecursively()
        entries.names().forEach(entries::delete)
    }

    @Test
    fun theSettingsAreInForce() = runBlocking<Unit> {
        val settings = mapOf(
            "journal_mode" to "wal",
            "synchronous" to "2",
            "foreign_keys" to "1",
            "secure_delete" to "1",
            "cache_size" to "-4096",
            "journal_size_limit" to "4194304",
            "cipher_memory_security" to "0"
        )
        val db = databases().open(NAME)
        // Also in the second transaction, and after other settings of the library had their turn.
        repeat(2) {
            assertEquals(settings, db.read { settings.mapValues { (name, _) -> it.text("PRAGMA $name") } })
        }
    }

    @Test
    fun theFilesSayNothing() = runBlocking<Unit> {
        val db = databases().open(NAME)
        db.write {
            it.execute("CREATE TABLE household_visits (answer TEXT, photo BLOB)")
            it.execute(
                "INSERT INTO household_visits VALUES (?, ?)",
                "an answer nobody may read",
                ByteArray(100_000) { 65 }
            )
        }
        val traces = listOf("household_visits", "an answer nobody", "SQLite format 3", "A".repeat(32))

        fun assertSilent(least: Int) {
            val all =
                checkNotNull(folder.listFiles()).associate { it.name to it.readBytes().toString(Charsets.ISO_8859_1) }
            assertTrue(all.keys.toString(), all.keys.size >= least)
            for ((file, text) in all) for (trace in traces) assertFalse("$trace in $file", trace in text)
        }
        // The database, its log, the log's index and the key; after closing the database and the key.
        assertSilent(4)
        db.close()
        assertSilent(2)
        assertEquals("an answer nobody may read", db().read { it.text("SELECT answer FROM household_visits") })
    }

    @Test
    fun aWrongKeyOpensNothingAndHarmsNothing() = runBlocking<Unit> {
        filled(databases())
        val before = File(folder, "$NAME.db").readBytes()
        val wrong = object : KeyWrap by wrap {
            override fun unwrap(name: String, wrapped: ByteArray) = ByteArray(32)
        }
        val db = databases(folder, wrong).open(NAME)
        repeat(2) { assertFault(PhoneFault.Code.STORAGE_UNAVAILABLE) { db.read { it.text("SELECT 1") } } }
        assertArrayEquals(before, File(folder, "$NAME.db").readBytes())
        assertEquals("1", db().read { it.text("SELECT count(*) FROM t") })
    }

    @Test
    fun aKeyIsOfNoUseForAnotherDatabase() = runBlocking<Unit> {
        filled(databases())
        filled(databases(), "other")
        File(folder, "other.key").copyTo(File(folder, "$NAME.key"), overwrite = true)
        assertFault(PhoneFault.Code.STORAGE_UNAVAILABLE) { db().read { it.text("SELECT 1") } }
    }

    @Test
    fun aDamagedFileIsReportedAndKept() = runBlocking<Unit> {
        filled(databases(), pieces = 3)
        val file = File(folder, "$NAME.db")
        val bytes = file.readBytes()
        for (i in bytes.size / 2 until bytes.size step 4096) bytes[i] = (bytes[i] + 1).toByte()
        file.writeBytes(bytes)
        val db = db()
        val read: suspend () -> Unit = {
            db.read { it.scan("SELECT * FROM pieces") { row -> row.blob(1).isNotEmpty() } }
        }
        assertFault(PhoneFault.Code.STORAGE_UNAVAILABLE, read)
        assertArrayEquals(bytes, file.readBytes())
        // Once the disk reads right again, so does the database; nothing has to be restarted.
        bytes.indices.filter { it >= bytes.size / 2 && (it - bytes.size / 2) % 4096 == 0 }
            .forEach { bytes[it] = (bytes[it] - 1).toByte() }
        file.writeBytes(bytes)
        read()
    }

    /** What a killed app leaves is what lies on the disk at that moment. */
    @Test
    fun aKilledAppLeavesTheLastFinishedWrite() = runBlocking<Unit> {
        val db = filled(databases())

        fun killed() {
            copy.deleteRecursively()
            folder.copyRecursively(copy)
        }
        db.write {
            // More than the cache holds, so that part of it has gone to the disk before the end.
            for (n in 0 until 8) it.execute("INSERT INTO pieces VALUES (?, ?)", n, Random(n).nextBytes(MIB))
            it.execute("UPDATE t SET n = 2")
            assertTrue(File(folder, "$NAME.db-wal").length() > MIB)
            killed()
        }

        suspend fun left() = databases(copy).open(NAME).run {
            read {
                it.text("SELECT n || ' ' || (SELECT count(*) FROM pieces) FROM t") to it.text("PRAGMA integrity_check")
            }
                .also { close() }
        }
        assertEquals("1 0" to "ok", left())
        killed()
        assertEquals("2 8" to "ok", left())
        assertEquals("2 8", db.read { it.text("SELECT n || ' ' || (SELECT count(*) FROM pieces) FROM t") })
    }

    @Test
    fun aFullDiskUndoesTheWriteAndIsReported() = runBlocking<Unit> {
        val db = filled(databases())
        val pages = db.read { it.text("PRAGMA page_count") }.toInt()
        db.read { it.text("PRAGMA max_page_count = ${pages + 600}") }
        assertFault(PhoneFault.Code.STORAGE_FULL) {
            db.write {
                it.execute("UPDATE t SET n = 2")
                for (n in 0 until 9) it.execute("INSERT INTO pieces VALUES (?, ?)", n, ByteArray(MIB))
            }
        }
        assertEquals("1", db.read { it.text("SELECT n FROM t") })
        // What still fits is stored.
        db.write {
            it.execute("UPDATE t SET n = 3")
            it.execute("INSERT INTO pieces VALUES (?, ?)", 0, ByteArray(MIB))
        }
        assertEquals("3 1", db.read { it.text("SELECT n || ' ' || (SELECT count(*) FROM pieces) FROM t") })
    }

    @Test
    fun aMistakeInTheSqlIsNotTakenForAFault() = runBlocking<Unit> {
        val db = filled(databases())
        assertThrows(SQLiteConstraintException::class.java) {
            runBlocking { db.write { w -> repeat(2) { w.execute("INSERT INTO pieces VALUES (1, NULL)") } } }
        }
        assertEquals("0", db.read { it.text("SELECT count(*) FROM pieces") })
    }

    @Test
    fun aLongFileDoesNotFillTheMemory() = runBlocking<Unit> {
        val pieces = 48
        val db = filled(databases(), pieces = pieces)
        val before = Debug.getNativeHeapAllocatedSize()
        var most = 0L
        var seen = 0
        db.read { reader ->
            reader.scan("SELECT n, data FROM pieces ORDER BY n") {
                assertEquals(MIB, it.blob(1).size)
                most = maxOf(most, Debug.getNativeHeapAllocatedSize() - before)
                ++seen < pieces
            }
        }
        assertEquals(pieces, seen)
        assertTrue("$most bytes", most < 16 * MIB)
    }

    @Test
    fun deletingLeavesNoFileAndNoKey() = runBlocking<Unit> {
        val all = databases()
        filled(all)
        filled(all, "other")
        assertEquals(setOf(NAME, "other"), entries.names())
        all.delete(NAME)
        assertEquals(setOf("other"), entries.names())
        assertTrue(checkNotNull(folder.list()).all { it.startsWith("other.") })
        all.delete("other")
        assertEquals(0, folder.list()?.size)
        assertEquals(emptySet<String>(), entries.names())
    }

    private fun db(): Database = databases().open(NAME)

    private suspend fun filled(all: Databases, name: String = NAME, pieces: Int = 0): Database =
        all.open(name).also { db ->
            db.write {
                it.execute("CREATE TABLE t (n INTEGER)")
                it.execute("INSERT INTO t VALUES (1)")
                it.execute("CREATE TABLE pieces (n INTEGER PRIMARY KEY, data BLOB)")
            }
            for (n in 0 until pieces) {
                db.write { it.execute("INSERT INTO pieces VALUES (?, ?)", n, Random(n).nextBytes(MIB)) }
            }
            // Into the database file itself, which is what the tests look at.
            db.close()
        }.let { all.open(name) }

    private fun io.github.obhijatra.app.sync.device.phone.Reader.text(sql: String): String =
        query(sql) { it.text(0) }.single()

    private fun assertFault(code: PhoneFault.Code, work: suspend () -> Unit) {
        assertEquals(code, assertThrows(PhoneFault::class.java) { runBlocking { work() } }.code)
    }

    private companion object {
        const val NAME = "vault-a"
        const val MIB = 1024 * 1024
    }
}
