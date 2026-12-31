// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.sync.device.DeviceError.Code.APP_TOO_OLD
import io.github.obhijatra.app.sync.device.DeviceError.Code.NOT_FOUND
import io.github.obhijatra.app.sync.device.phone.JdbcDatabases
import io.github.obhijatra.app.sync.device.phone.TestPhone
import io.github.obhijatra.app.sync.device.vault.RecordSummary.State
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** How the layout of the databases changes from one version of the app to the next. */
class LayoutTest {
    private val first: Migration = { it.execute("CREATE TABLE extra (name TEXT PRIMARY KEY NOT NULL, value TEXT)") }

    private suspend fun Store.value(): String? =
        read { tx -> tx.query("SELECT value FROM extra WHERE name = 'a'") { it.text(0) }.firstOrNull() }

    private suspend fun Store.version(): Long = read { tx -> tx.query("PRAGMA user_version") { it.long(0) }.single() }

    @Test
    fun `it is changed step by step, and data survives`() = onPhone {
        val old = Store(phone.databases, "layout", listOf(first))
        old.write { it.execute("INSERT INTO extra VALUES ('a', 'old')") }
        assertEquals(1, old.version())
        old.close()
        val runs = mutableListOf<Int>()
        val new = Store(
            phone.databases,
            "layout",
            listOf(
                { runs += 1 },
                {
                    runs += 2
                    it.execute("UPDATE extra SET value = value || ' and new'")
                },
                { runs += 3 }
            )
        )
        assertEquals("old and new", new.value())
        assertEquals(listOf(2, 3), runs)
        assertEquals(3, new.version())
        new.close()
        assertEquals("old and new", new.value())
        assertEquals(listOf(2, 3), runs)
        new.close()
        // The older app must not touch what it does not understand.
        assertFails(APP_TOO_OLD) { old.value() }
        assertFails(APP_TOO_OLD) { old.write { it.execute("DELETE FROM extra") } }
        assertEquals("old and new", new.value())
    }

    @Test
    fun `it stays as it was when a step fails`() = onPhone {
        val old = Store(phone.databases, "layout", listOf(first))
        old.write { it.execute("INSERT INTO extra VALUES ('a', 'old')") }
        old.close()
        val broken = Store(
            phone.databases,
            "layout",
            listOf(
                first,
                {
                    it.execute("CREATE TABLE more (x)")
                    it.execute("UPDATE extra SET value = 'half'")
                    error("a fault in a migration")
                }
            )
        )
        repeat(2) {
            val e = runCatching { broken.value() }.exceptionOrNull()
            assertEquals("a fault in a migration", e?.message)
        }
        // As if the newer app had never been here.
        assertEquals("old", old.value())
        assertEquals(1, old.version())
    }

    @Test
    fun `a store that was deleted does not come back empty`() = onPhone {
        val store = Store(phone.databases, "layout", listOf(first))
        store.write { it.execute("INSERT INTO extra VALUES ('a', 'old')") }
        assertTrue("layout" in phone.databases.names())
        store.destroy()
        assertFails(NOT_FOUND) { store.value() }
        assertFalse("layout" in phone.databases.names())
        assertEquals(person, phone.databases.names().firstNotNullOf(::personOf))
        assertNull(personOf("registry"))
    }

    @Test
    fun `a person's store of a newer app is not opened`() = onPhone {
        vault.db.write { it.execute("PRAGMA user_version = ${vaultMigrations.size + 1}") }
        assertFails(APP_TOO_OLD) { reopen() }
        // Nothing of it is changed by trying, and the try is not counted against the person.
        vault.db.close()
        val raw = JdbcDatabases(phone.folder).open("vault-$person")
        val version = raw.read { tx -> tx.query("PRAGMA user_version") { it.long(0) }.single() }
        assertEquals(vaultMigrations.size + 1L, version)
        assertEquals(0, row().wrongPins)
        raw.close()
    }

    @Test
    fun `what the first version of the app has stored is all there after every migration`() = onPhone {
        VersionOne(TestPhone(phone.folder.resolve("old"), test.testScheduler, phone.keys)).make()
        val phone = TestPhone(phone.folder.resolve("old"), test.testScheduler, phone.keys)
        val old = TestStore(phone).vault(VersionOne.PERSON)
        old.unlock(GOOD_PIN)
        assertEquals("bn", old.library.setting("language"))
        assertEquals(listOf("v1", "Trees"), old.library.forms().flatMap { listOf(it.ready, it.item.name) })
        assertEquals("<h:html/>", old.library.xform("v1"))

        val draft = old.records.list(State.DRAFT).single()
        assertEquals(Answers("<data>draft-1</data>", "draft-1", "page 2"), old.records.open(draft.id).answers)
        val file = old.files.list(draft.id).single()
        assertArrayEquals(madeUp(PIECE + 1), old.contentOf(file.id))

        val waiting = old.records.list(State.WAITING).single()
        assertEquals(listOf("record-1", 2L, 6L), waiting.run { listOf(title, sent, size) })
        val p = old.db.read { Tables.outbox.all(it) }.single()
        assertEquals("sealed", old.outbox.read(p, 0, 0, 6).decodeToString())
        assertEquals(p.hash, old.outbox.chain().last)
        assertEquals(ListRow("oak", "Oak", 4, 3, mapOf("height" to "13")), old.rows.row("list-1", "oak"))
        assertEquals(ListRow("row-2", "Palm", 1, 1, emptyMap()), old.rows.row("list-1", "row-2"))
        // And it goes on from there.
        assertEquals(2, old.finish(draft.id).seq)
        assertEquals(vaultMigrations.size.toLong(), old.db.version())
        assertEquals(registryMigrations.size.toLong(), old.registry.db.version())
    }
}
