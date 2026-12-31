// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.android

import io.github.obhijatra.app.sync.device.phone.PhoneFault
import java.io.File
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

/** The app may die between any two steps; each test starts from the files that such a moment leaves. */
class DatabaseFilesTest {
    @get:Rule
    val temporary = TemporaryFolder()

    private lateinit var folder: File
    private val wrap = FakeWrap()

    @Before
    fun setUp() {
        folder = File(temporary.root, "databases")
    }

    /** A new object, as after a restart of the app. */
    private fun files() = DatabaseFiles(folder, wrap)

    /** Makes a database as SQLite would, and returns its key. */
    private fun made(name: String = "a"): ByteArray = files().key(name).also {
        for (ending in listOf("", "-wal", "-shm")) File(files().database(name).path + ending).writeText("data")
    }

    private fun onDisk() = folder.list().orEmpty().toSet()

    @Test
    fun aNewDatabaseGetsARandomKeyThatStays() {
        assertEquals(emptySet<String>(), files().names())
        val key = made()
        assertEquals(32, key.size)
        assertArrayEquals(key, files().key("a"))
        assertFalse(key.contentEquals(made("b")))
        assertEquals(setOf("a", "b"), files().names())
        assertEquals(File(folder, "a.db"), files().database("a"))
        assertFalse(File(folder, "a.key").readBytes().contentEquals(key))
    }

    @Test
    fun diedBeforeTheKeyWasComplete() {
        folder.mkdirs()
        File(folder, "a.key.new").writeBytes(ByteArray(5))
        val key = made()
        assertArrayEquals(key, files().key("a"))
        assertFalse(File(folder, "a.key.new").exists())
    }

    @Test
    fun diedBetweenTheKeyAndTheDatabase() {
        val key = files().key("a")
        assertEquals(emptySet<String>(), files().names())
        assertArrayEquals(key, files().key("a"))
        // SQLite makes the file before it writes to it.
        File(folder, "a.db").createNewFile()
        assertArrayEquals(key, files().key("a"))
    }

    @Test
    fun anEmptyDatabaseStartsAfreshWhenItsKeyIsOfNoUse() {
        val key = files().key("a")
        File(folder, "a.db").createNewFile()
        wrap.delete("a")
        val next = made()
        assertFalse(key.contentEquals(next))
        assertArrayEquals(next, files().key("a"))
    }

    @Test
    fun aDatabaseThatCannotBeOpenedIsReportedAndLeftAlone() {
        val damages = listOf<() -> Unit>(
            { File(folder, "a.key").delete() },
            { File(folder, "a.key").appendBytes(ByteArray(1)) },
            { wrap.delete("a") }
        )
        for (damage in damages) {
            made()
            damage()
            repeat(2) {
                val fault = assertThrows(PhoneFault::class.java) { files().key("a") }
                assertEquals(PhoneFault.Code.STORAGE_UNAVAILABLE, fault.code)
            }
            assertEquals("data", File(folder, "a.db").readText())
            assertEquals(setOf("a"), files().names())
            // Whoever is told may decide to give the data up.
            files().delete("a")
        }
    }

    @Test
    fun aLogWithoutItsDatabaseIsDataToo() {
        made()
        File(folder, "a.db").delete()
        File(folder, "a.key").delete()
        assertThrows(PhoneFault::class.java) { files().key("a") }
    }

    @Test
    fun deletingLeavesNothing() {
        val key = made()
        made("b")
        File(folder, "a.db-journal").createNewFile()
        files().delete("a")
        files().delete("a")
        files().delete("never there")
        assertEquals(setOf("b.db", "b.db-wal", "b.db-shm", "b.key"), onDisk())
        assertEquals(setOf("b"), wrap.keys.keys)
        assertFalse(key.contentEquals(files().key("a")))
    }

    @Test
    fun diedWhileDeleting() {
        val left = listOf("a.db", "a.db-wal", "a.db-shm")
        for (removed in 0..left.size) {
            for (keyGone in listOf(false, true)) {
                val key = made()
                assertTrue(File(folder, "a.key").renameTo(File(folder, "a.deleted")))
                left.take(removed).forEach { File(folder, it).delete() }
                if (keyGone) wrap.delete("a")
                assertEquals(emptySet<String>(), files().names())
                assertFalse(key.contentEquals(files().key("a")))
                assertEquals(setOf("a.key"), onDisk())
                files().delete("a")
                assertEquals(emptySet<String>(), onDisk())
            }
        }
    }

    @Test
    fun aKeyStoreThatFailsWhileDeletingIsAskedAgain() {
        made()
        wrap.fault = PhoneFault(PhoneFault.Code.KEYS_UNAVAILABLE)
        assertThrows(PhoneFault::class.java) { files().delete("a") }
        assertEquals(emptySet<String>(), files().names())
        assertThrows(PhoneFault::class.java) { files().key("a") }
        wrap.fault = null
        files().delete("a")
        assertEquals(emptySet<String>(), onDisk())
        assertEquals(emptySet<String>(), wrap.keys.keys)
    }

    @Test
    fun whatIsLeftOfADeletedDatabaseGoesAlsoWhenNobodyAsksForItsName() {
        made()
        made("b")
        assertTrue(File(folder, "a.key").renameTo(File(folder, "a.deleted")))
        assertEquals(setOf("b"), files().names())
        assertEquals(setOf("b.db", "b.db-wal", "b.db-shm", "b.key"), onDisk())
        assertEquals(setOf("b"), wrap.keys.keys)
    }

    @Test
    fun whatCannotBeClearedAwayNowGoesTheNextTime() {
        made()
        wrap.fault = PhoneFault(PhoneFault.Code.KEYS_UNAVAILABLE)
        assertThrows(PhoneFault::class.java) { files().delete("a") }
        assertEquals(emptySet<String>(), files().names())
        assertEquals(setOf("a.deleted"), onDisk())
        wrap.fault = null
        assertEquals(emptySet<String>(), files().names())
        assertEquals(emptySet<String>(), onDisk())
        assertEquals(emptySet<String>(), wrap.keys.keys)
    }

    @Test
    fun aKeyStoreThatFailsWhileMakingLeavesNoKey() {
        wrap.fault = PhoneFault(PhoneFault.Code.KEYS_UNAVAILABLE)
        assertThrows(PhoneFault::class.java) { files().key("a") }
        wrap.fault = null
        assertArrayEquals(made(), files().key("a"))
    }

    @Test
    fun anyNameWillDo() {
        val names = setOf("vault-a/b", "..", "ক খ", "a%2Fb", "a.key", "a")
        names.forEach { made(it) }
        assertEquals(names, files().names())
        assertEquals(setOf(folder), temporary.root.listFiles()?.toSet())
        names.forEach { files().delete(it) }
        assertEquals(emptySet<String>(), onDisk())
    }

    private class FakeWrap : KeyWrap {
        val keys = mutableMapOf<String, ByteArray>()
        var fault: PhoneFault? = null

        override fun wrap(name: String, key: ByteArray): ByteArray {
            fault?.let { throw it }
            val pad = ByteArray(key.size) { (17 * keys.size + it + 1).toByte() }
            keys[name] = pad
            return ByteArray(key.size) { (key[it] + pad[it]).toByte() }
        }

        override fun unwrap(name: String, wrapped: ByteArray): ByteArray? {
            fault?.let { throw it }
            val pad = keys[name]?.takeIf { it.size == wrapped.size } ?: return null
            return ByteArray(pad.size) { (wrapped[it] - pad[it]).toByte() }
        }

        override fun delete(name: String) {
            fault?.let { throw it }
            keys.remove(name)
        }
    }
}
