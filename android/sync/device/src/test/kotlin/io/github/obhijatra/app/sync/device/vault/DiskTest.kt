// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.core.crypto.sha256
import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.sync.device.DeviceError.Code.DAMAGED
import io.github.obhijatra.app.sync.device.DeviceError.Code.WRONG_PIN
import io.github.obhijatra.app.sync.device.phone.TestPhone
import java.io.File
import java.io.RandomAccessFile
import java.sql.DriverManager
import kotlinx.serialization.builtins.serializer
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

private const val SECRET = "MARKER-9f3a"

/** What a copy of the files says without the PIN, and what becomes of somebody who changes them. */
class DiskTest {
    /** Puts the marker everywhere where something of a person can be. */
    private suspend fun Place.fill(): String {
        val change = """{"name":"$SECRET","settings":{"allow_edit_sent":true}}"""
        vault.addForm("form-1", "<h:html>$SECRET</h:html>", change)
        val record = vault.newDraft(
            version = "form-1-v1",
            xml = "<data>$SECRET</data>",
            title = SECRET,
            place = SECRET
        )
        vault.addFile(record, "$SECRET.txt", SECRET.repeat(200_000).toByteArray(), "text/$SECRET")
        vault.library.setSetting("name", SECRET)
        val rows = listOf(PulledRow("row-1", SECRET, SECRET, 1, mapOf("age" to SECRET)))
        vault.pull(
            Pulled(
                mapOf("list-1" to rows),
                objects = listOf(
                    Triple("message", "message-1", """{"title":"$SECRET","body":"$SECRET"}"""),
                    Triple("project", "project-1", """{"name":"$SECRET"}"""),
                    Triple("list", "list-1", """{"project":"project-1","name":"$SECRET","properties":["age"]}""")
                )
            )
        )
        return record
    }

    @Test
    fun `the files of the databases never say an answer, a name or a PIN`() = onPhone {
        useWriteAheadLog()
        val names = store.registry.lock("person|$person|names", String.serializer(), SECRET)
        store.registry.change(person) { it.copy(names = names) }
        val draft = fill()
        val first = vault.newDraft(version = "form-1-v1", xml = "<data>$SECRET</data>", title = SECRET)
        vault.addFile(first, "$SECRET.jpg", SECRET.repeat(1000).toByteArray())
        val sent = vault.finish(first)
        vault.newDraft(version = "form-1-v1", xml = SECRET, title = SECRET, corrects = first)
        vault.library.trust.accept(vault.records.formOf(first), listOf(siteIdentity.recipient))
        // What was deleted or replaced must not be left over either.
        vault.records.save(draft, Answers("<data>$SECRET 2</data>", "$SECRET 2"))
        vault.files.remove(vault.files.list(draft).map { it.id })
        vault.received(sent)
        assertFails(WRONG_PIN) { vault.unlock(BAD_PIN) }
        assertSaysNothing(phone.folder)
        val kinds = phone.folder.list().orEmpty().map { it.substringAfterLast('.') }.toSet()
        assertEquals(setOf("db", "db-wal", "db-shm"), kinds)
        // With the other kind of journal there is one more file while a transaction runs.
        vault.db.close()
        store.registry.db.close()
        useWriteAheadLog(false)
        reopen()
        vault.db.write { tx ->
            Tables.settings.clear(tx)
            assertTrue(phone.folder.list().orEmpty().any { it.endsWith("-journal") })
            assertSaysNothing(phone.folder)
        }
    }

    /** As Android does. The file remembers it. */
    private fun Place.useWriteAheadLog(on: Boolean = true) {
        for (file in phone.folder.listFiles().orEmpty().filter { it.name.endsWith(".db") }) {
            DriverManager.getConnection("jdbc:sqlite:$file").use {
                it.createStatement().use { s -> s.execute("PRAGMA journal_mode = ${if (on) "WAL" else "DELETE"}") }
            }
        }
    }

    private fun assertSaysNothing(folder: File) {
        val files = folder.walk().filter { it.isFile }.toList()
        assertTrue(files.any { it.name == "registry.db" } && files.any { it.name.startsWith("vault-") })
        // The PINs also in Bangla digits, and hashes that anybody could compare.
        val known = listOf(SECRET, "MARKER", GOOD_PIN, BAD_PIN, "\u09ea\u09ee\u09e8\u09ef\u09e7\u09eb", "household") +
            listOf(GOOD_PIN, "<h:html>$SECRET</h:html>").map(::sha256)
        for (file in files) {
            val bytes = file.readBytes()
            for (text in known) {
                val at = bytes.indexOf(text.utf8())
                assertEquals("${file.name} says ${known.indexOf(text)}", -1, at)
            }
        }
        assertTrue(files.sumOf { it.length() } > 100_000)
    }

    private fun ByteArray.indexOf(part: ByteArray): Int =
        (0..size - part.size).firstOrNull { at -> part.indices.all { this[at + it] == part[it] } } ?: -1

    @Test
    fun `the search finds what is there`() = onPhone {
        vault.db.write { it.execute("INSERT INTO meta (name, plain) VALUES ('x', ?)", "so $SECRET it is") }
        val found = phone.folder.walk().filter { it.isFile }.any { it.readBytes().indexOf(SECRET.utf8()) >= 0 }
        assertTrue(found)
    }

    @Test
    fun `nothing opens in another place, nor for another person`() = onPhone {
        val a = fill()
        val b = vault.newDraft(version = "form-1-v1")

        suspend fun swapBodies() = vault.db.write { tx ->
            val (x, y) = listOf(a, b).map { checkNotNull(Tables.bodies.get(tx, it)) }
            Tables.bodies.put(tx, BodyRow(a, y.box))
            Tables.bodies.put(tx, BodyRow(b, x.box))
        }

        suspend fun swapHeads() = vault.db.write { tx ->
            val (x, y) = listOf(a, b).map { checkNotNull(Tables.records.get(tx, it)) }
            Tables.records.put(tx, x.copy(box = y.box))
            Tables.records.put(tx, y.copy(box = x.box))
        }
        for (swap in listOf(::swapBodies, ::swapHeads)) {
            swap()
            assertFails(DAMAGED) { vault.records.open(a) }
            swap()
            assertEquals(SECRET, vault.records.open(a).summary.title)
        }

        // The same value in the store of another person on the same phone.
        val other = store.vault(store.addPerson("person-2"))
        other.unlock(GOOD_PIN)
        other.addForm()
        val theirs = other.newDraft()
        val mine = vault.db.read { checkNotNull(Tables.bodies.get(it, a)) }
        other.db.write { Tables.bodies.put(it, BodyRow(theirs, mine.box)) }
        assertFails(DAMAGED) { other.records.open(theirs) }
        // What the phone keeps with its own key is tied to its place as well.
        val box = store.registry.lock("one", String.serializer(), SECRET)
        assertEquals(SECRET, store.registry.open("one", String.serializer(), box))
        assertFails(DAMAGED) { store.registry.open("another", String.serializer(), box) }
    }

    @Test
    fun `the files of one phone are of no use on another`() = onPhone {
        val copy = checkNotNull(phone.folder.parentFile).resolve("${phone.folder.name}-copy")
        try {
            phone.folder.copyRecursively(copy)
            val thief = TestStore(TestPhone(copy, test.testScheduler))
            // Another phone has keys of the same names, but not the same keys.
            thief.phone.keys.createFactor(Pins.factorOf(person))
            assertFails(WRONG_PIN) { thief.vault(person).unlock(GOOD_PIN) }
        } finally {
            copy.deleteRecursively()
        }
    }

    @Test
    fun `any changed byte of a wrapped key is noticed`() = onPhone {
        val good = checkNotNull(row().wrapping)
        for (at in listOf(0, 11, 12, 30, good.box.size - 1)) {
            val box = good.box.copyOf().also { it[at] = (it[at].toInt() xor 1).toByte() }
            store.registry.change(person) { it.with(Wrapping(good.salt, good.cost, box)) }
            assertFails(WRONG_PIN) { reopen() }
            store.registry.change(person) { it.with(good).copy(wrongPins = 0) }
        }
        reopen()
    }

    @Test
    fun `a database file cut off by a fault of the disk is reported and not taken for an empty one`() = onPhone {
        vault.addForm()
        vault.db.close()
        val file = phone.folder.resolve("vault-$person.db")
        RandomAccessFile(file, "rw").use { it.setLength(it.length() / 2) }
        val e = runCatching { reopen().library.forms() }.exceptionOrNull()
        assertTrue("$e", e != null)
    }
}
