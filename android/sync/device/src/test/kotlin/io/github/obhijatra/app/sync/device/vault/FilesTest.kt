// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.core.crypto.sha256
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code.BAD_FILE_NAME
import io.github.obhijatra.app.sync.device.DeviceError.Code.DAMAGED
import io.github.obhijatra.app.sync.device.DeviceError.Code.FILE_DAMAGED
import io.github.obhijatra.app.sync.device.DeviceError.Code.FILE_TOO_LARGE
import io.github.obhijatra.app.sync.device.DeviceError.Code.LOCKED
import io.github.obhijatra.app.sync.device.DeviceError.Code.NOT_A_DRAFT
import io.github.obhijatra.app.sync.device.DeviceError.Code.NOT_FOUND
import io.github.obhijatra.app.sync.device.DeviceError.Code.STORAGE_FULL
import io.github.obhijatra.app.sync.device.DeviceError.Code.TOO_MANY_FILES
import io.github.obhijatra.app.sync.device.phone.Writer
import java.io.IOException
import java.io.InputStream
import java.sql.DriverManager
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.launch
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class FilesTest {
    private suspend fun Place.draft(): String {
        vault.addForm()
        return vault.newDraft()
    }

    private suspend fun Vault.pieces(): Long = db.read { tx ->
        tx.query("SELECT count(*) FROM chunks") { it.long(0) }.single()
    }

    @Test
    fun `files come back as they were, whatever their size`() = onPhone {
        val record = draft()
        for (size in listOf(0, 1, PIECE - 1, PIECE, PIECE + 1, 5 * PIECE / 2)) {
            val data = madeUp(size)
            // Whether the size is known before makes no difference.
            val file = vault.addFile(record, "photo.jpg", data)
            val other = vault.files.add(record, "other.jpg", "image/jpeg; quality=1", data.inputStream())
            assertEquals(listOf(other, file), vault.files.list(record))
            val all = size.toLong()
            assertEquals(StoredFile(file.id, record, "photo.jpg", "image/jpeg", all, all, true, ""), file)
            assertEquals("image/jpeg", other.type)
            assertEquals(file, vault.files.get(file.id))
            for (id in listOf(file.id, other.id)) assertArrayEquals(data, vault.contentOf(id))
            assertEquals(2 * (lastPiece(all) + 1L), vault.pieces())
        }
    }

    @Test
    fun `a file can be read from any place`() = onPhone {
        val data = madeUp(2 * PIECE + 100)
        val content = vault.files.content(vault.addFile(draft(), "sound.m4a", data).id)
        assertEquals(data.size.toLong(), content.size)
        val some = ByteArray(1000)
        for (at in listOf(0, 1, PIECE - 1, PIECE, 2 * PIECE - 999, 2 * PIECE + 99, 7)) {
            val n = content.readAt(at.toLong(), some)
            assertTrue(n > 0)
            assertArrayEquals(data.copyOfRange(at, at + n), some.copyOf(n))
        }
        assertEquals(-1, content.readAt(data.size.toLong(), some))
        assertEquals(-1, content.readAt(1L shl 40, some))
        assertEquals(3, content.readAt(5, some, offset = 10, length = 3))
        assertArrayEquals(data.copyOfRange(5, 8), some.copyOfRange(10, 13))
        assertEquals(0, content.readAt(5, some, 0, 0))

        content.stream().use { stream ->
            assertEquals(PIECE + 10L, stream.skip(PIECE + 10L))
            assertEquals(data[PIECE + 10].toInt() and 0xff, stream.read())
            assertEquals(PIECE - 11, stream.available())
            assertEquals(data.size - PIECE - 11, stream.readBytes().size)
            assertEquals(-1, stream.read())
            assertEquals(0, stream.available())
            assertEquals(0, stream.skip(5))
        }
    }

    @Test
    fun `an open file cannot be read any more once the store is locked`() = onPhone {
        val content = vault.files.content(vault.addFile(draft(), "a.jpg", madeUp(100)).id)
        val stream = content.stream()
        assertEquals(0, stream.read())
        vault.lockNow()
        assertFails(LOCKED) { stream.read() }
        assertFails(LOCKED) { content.readAt(0, ByteArray(1)) }
        vault.unlock(GOOD_PIN)
        assertEquals(31, stream.read())
    }

    @Test
    fun `a file of the same name is replaced, whatever its case`() = onPhone {
        val record = draft()
        vault.addFile(record, "Photo.jpg", "one".toByteArray())
        vault.addFile(record, "sound.m4a", "sound".toByteArray(), "audio/mp4")
        vault.addFile(record, "photo.JPG", "two".toByteArray())
        val files = vault.files.list(record)
        assertEquals(listOf("photo.JPG", "sound.m4a"), files.map { it.name })
        assertEquals("two", vault.contentOf(files[0].id).decodeToString())
        assertEquals(2, vault.pieces())
        vault.files.remove(files.map { it.id })
        assertEquals(emptyList<StoredFile>(), vault.files.list(record))
        assertEquals(0, vault.pieces())
        assertNull(vault.files.get(files[0].id))
        assertFails(NOT_FOUND) { vault.files.content(files[0].id) }
    }

    @Test
    fun `names that are paths or cannot be seen are refused, and those of any script are not`() = onPhone {
        val record = draft()
        val bad = listOf("", ".hidden", "a/b", "a\\b", "a\u0000", "a\nb", "\u0085", "x".repeat(201))
        for (name in bad) assertFails(BAD_FILE_NAME) { vault.addFile(record, name, madeUp(1)) }
        val good = listOf("\u099b\u09ac\u09bf.jpg", "\ud83d\ude00".repeat(200))
        for (name in good) vault.addFile(record, name, madeUp(1))
        assertEquals(good.toSet(), vault.files.list(record).map { it.name }.toSet())
    }

    @Test
    fun `files go only into drafts that exist, and leave nothing behind`() = onPhone {
        assertFails(NOT_A_DRAFT) { vault.addFile("nothing", "a.jpg", madeUp(1)) }
        val record = draft()
        vault.db.write { tx ->
            Tables.records.put(tx, checkNotNull(Tables.records.get(tx, record)).copy(state = RecordState.FINAL))
        }
        assertFails(NOT_A_DRAFT) { vault.addFile(record, "a.jpg", madeUp(1)) }
        assertEquals(0, vault.pieces())
        assertEquals(0, vault.db.read { Tables.files.count(it) })
    }

    @Test
    fun `a file that is too large is refused, known before or not`() = onPhone {
        val record = draft()
        vault.putObject("site", "site-1", json("""{"policy":{"max_file_bytes":${1 shl 20}}}"""))
        assertEquals(PIECE.toLong(), vault.policy().maxFileBytes)
        assertFails(FILE_TOO_LARGE) { vault.addFile(record, "a.jpg", madeUp(PIECE + 1)) }
        assertFails(FILE_TOO_LARGE) { vault.files.add(record, "a.jpg", "", madeUpStream(1L shl 40)) }
        assertEquals(0, vault.pieces())
        vault.addFile(record, "a.jpg", madeUp(PIECE))
    }

    @Test
    fun `a record has 500 files at most, and the last one can still be replaced`() = onPhone {
        val record = draft()
        repeat(MOST_FILES) { vault.addFile(record, "$it.jpg", madeUp(1)) }
        assertFails(TOO_MANY_FILES) { vault.addFile(record, "one more.jpg", madeUp(1)) }
        vault.addFile(record, "7.JPG", madeUp(2))
        assertEquals(MOST_FILES, vault.files.list(record).size)
    }

    @Test
    fun `space is kept for the answers`() = onPhone {
        val record = draft()
        phone.space = 25L shl 20
        vault.addFile(record, "a.jpg", madeUp(PIECE))
        assertFails(STORAGE_FULL) { vault.files.add(record, "b.mp4", "", madeUpStream(6L shl 20), 6L shl 20) }
        phone.space = 20L shl 20
        // The size is not known, so it is noticed on the way.
        assertFails(STORAGE_FULL) { vault.files.add(record, "c.mp4", "", madeUpStream(6L shl 20)) }
        // Many small files fill a phone as well.
        assertFails(STORAGE_FULL) { vault.files.add(record, "d.jpg", "", madeUpStream(10)) }
        assertFails(STORAGE_FULL) { vault.addFile(record, "e.jpg", madeUp(10)) }
        assertEquals(listOf("a.jpg"), vault.files.list(record).map { it.name })
        assertEquals(1, vault.pieces())
        // Answers are always tried.
        phone.space = 0
        vault.records.save(record, Answers("<data/>", "later"))
    }

    @Test
    fun `a source that fails or a person who stops waiting leaves nothing behind`() = onPhone(work = Dispatchers.IO) {
        val record = draft()
        val old = vault.addFile(record, "a.mp4", "old".toByteArray())
        val broken = object : InputStream() {
            private val some = madeUpStream(3L shl 20)

            override fun read(): Int = some.read().also { if (it < 0) throw IOException("the card was taken out") }

            override fun read(into: ByteArray, offset: Int, length: Int): Int =
                some.read(into, offset, length).also { if (it < 0) throw IOException("the card was taken out") }
        }
        val e = runCatching { vault.files.add(record, "a.mp4", "", broken) }.exceptionOrNull()
        assertEquals("the card was taken out", e?.message)
        assertEquals(1, vault.pieces())

        val begun = CompletableDeferred<Unit>()
        val slow = object : InputStream() {
            private val some = madeUpStream(1L shl 40)

            override fun read(): Int = some.read()

            override fun read(into: ByteArray, offset: Int, length: Int): Int {
                begun.complete(Unit)
                return some.read(into, offset, length)
            }
        }
        val adding = test.launch(Dispatchers.IO) { vault.files.add(record, "a.mp4", "", slow) }
        begun.await()
        adding.cancelAndJoin()
        assertEquals(1, vault.pieces())
        assertEquals(listOf(old), vault.files.list(record))
    }

    @Test
    fun `a downloaded file arrives in any parts and counts when its hash is right`() = onPhone {
        val data = madeUp(2 * PIECE + 500)
        val hash = sha256(data)
        val id = vault.files.idFor(hash)
        assertNotEquals(hash, id)
        assertEquals(id, reopen().files.idFor(hash))
        for (parts in listOf(1000, PIECE / 3, PIECE, PIECE + 1, data.size)) {
            vault.files.begin(id, LIBRARY, Label("sound.mp3", "audio/mpeg"), data.size.toLong())
            var at = 0
            for (part in data.asList().chunked(maxOf(parts, 50_000)).map { it.toByteArray() }) {
                at += part.size
                assertEquals(at.toLong(), vault.files.append(id, part))
            }
            assertFalse(checkNotNull(vault.files.get(id)).complete)
            assertTrue(vault.files.accept(id, hash))
            assertArrayEquals(data, vault.contentOf(id))
            assertEquals(3, vault.pieces())
        }
        assertFails(FILE_DAMAGED) { vault.files.append(id, ByteArray(1)) }

        vault.files.begin(id, LIBRARY, Label("sound.mp3", ""), 3)
        assertEquals(0, vault.pieces())
        vault.files.append(id, "bad".toByteArray())
        assertFalse(vault.files.accept(id, hash))
        assertNull(vault.files.get(id))
        assertFails(NOT_FOUND) { vault.files.append(id, ByteArray(1)) }

        vault.files.begin(id, LIBRARY, Label("empty.txt", ""), 0)
        vault.files.append(id, ByteArray(0))
        assertTrue(vault.files.accept(id, sha256(ByteArray(0))))
        assertEquals(0, vault.contentOf(id).size)
    }

    @Test
    fun `a downloaded file that is deleted while it is checked does not come back without its content`() = onPhone {
        val hash = vault.addLibraryFile("good".toByteArray())
        val id = vault.files.idFor(hash)
        phone.databases.fault = { sql ->
            if ("FROM chunks" in sql) {
                phone.databases.fault = {}
                DriverManager.getConnection("jdbc:sqlite:${phone.folder.resolve("vault-$person.db")}").use {
                    it.createStatement().use { s -> s.execute("DELETE FROM files") }
                }
            }
        }
        assertFails(NOT_FOUND) { vault.files.accept(id, hash) }
        assertNull(vault.files.get(id))
    }

    @Test
    fun `pieces that are missing, moved, cut off or changed are noticed`() = onPhone {
        val file = vault.addFile(draft(), "a.bin", madeUp(3 * PIECE))
        val row = checkNotNull(vault.files.row(file.id))
        val pieces = vault.db.read { tx -> List(3) { checkNotNull(Tables.chunks.get(tx, file.id, it)) } }
        val changed = pieces[1].copyOf().also { it[99] = (it[99].toInt() xor 1).toByte() }
        val damages = mapOf<String, (Writer) -> Unit>(
            "missing" to { tx -> Tables.chunks.delete(tx, file.id, 1) },
            "moved" to { tx ->
                Tables.chunks.put(tx, file.id, 0, box = pieces[1])
                Tables.chunks.put(tx, file.id, 1, box = pieces[0])
            },
            "changed" to { tx -> Tables.chunks.put(tx, file.id, 1, box = changed) },
            "cut off" to { tx -> Tables.files.put(tx, row.copy(size = 2L * PIECE)) },
            "said to be longer" to { tx -> Tables.files.put(tx, row.copy(size = 3L * PIECE + 1)) },
            "said to be shorter" to { tx -> Tables.files.put(tx, row.copy(size = 3L * PIECE - 1)) },
            "said to be empty" to { tx -> Tables.files.put(tx, row.copy(size = 0)) }
        )
        for ((what, damage) in damages) {
            vault.db.write(damage)
            val e = runCatching { vault.contentOf(file.id) }.exceptionOrNull()
            assertEquals(what, DAMAGED, (e as? DeviceError)?.code)
            vault.db.write { tx ->
                pieces.forEachIndexed { n, box -> Tables.chunks.put(tx, file.id, n, box = box) }
                Tables.files.put(tx, row)
            }
            assertEquals(3 * PIECE, vault.contentOf(file.id).size)
        }
    }
}
