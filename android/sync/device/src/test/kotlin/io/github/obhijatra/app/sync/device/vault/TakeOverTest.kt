// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.sync.device.DeviceError.Code.LOCKED
import io.github.obhijatra.app.sync.device.sync.OAK
import io.github.obhijatra.app.sync.device.sync.ShownRow
import io.github.obhijatra.app.sync.device.sync.newTreeForm
import io.github.obhijatra.app.sync.device.sync.visit
import io.github.obhijatra.app.sync.device.sync.visitForm
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/** A person who has joined again takes along what is in their earlier store. */
class TakeOverTest {
    private val list =
        """{"project":"project-1","name":"trees","title":"Trees","properties":["tree_name","height"]}"""
    private val oak = PulledRow("id-of-oak", OAK, "Oak", 1, mapOf("tree_name" to "Oak", "height" to "12"))
    private val trees = Pulled(mapOf("list-1" to listOf(oak)), objects = listOf(Triple("list", "list-1", list)))

    @Test
    fun `a record goes along with its files, its form and its changes`() = onPhone {
        vault.addForm("form-1", newTreeForm)
        vault.addForm("visit", visitForm)
        vault.pull(trees)
        val draft = vault.newDraft(version = "form-1-v1", place = "page 2")
        vault.addFile(draft, "a.jpg", madeUp(PIECE + 1))
        val visited = vault.newDraft("visit", "visit-v1", visit(OAK, "13", ShownRow("1", "1", "branch")))
        vault.finish(visited)

        val account = row().account
        val later = store.vault(store.addPerson("person-2") { it.copy(account = account) })
        later.unlock(GOOD_PIN)
        later.pull(trees)
        repeat(2) {
            for (id in listOf(draft, visited)) {
                val row = checkNotNull(vault.records.row(id))
                later.writing.write { later.records.take(vault.records, row, { it - 10 }) { it.copy(keepDays = 7) } }
            }
            later.changes.take(vault.changes.all())
        }
        assertEquals(Answers("<data><name>Rahima</name></data>", "Rahima", "page 2"), later.records.open(draft).answers)
        assertEquals(7, later.records.row(draft)?.keepDays)
        val file = later.files.list(draft).single()
        assertArrayEquals(madeUp(PIECE + 1), later.contentOf(file.id))
        assertEquals(newTreeForm, later.library.xform("form-1-v1"))
        assertEquals(visitForm, later.library.xform("visit-v1"))
        assertEquals(-9L, later.db.read { Tables.versions.get(it, "form-1-v1") }?.order)
        assertEquals("13", later.rows.row("list-1", OAK)?.data?.get("height"))
        assertEquals(2, later.db.read { Tables.records.count(it) })

        // What is here already stays as it is.
        later.records.save(draft, Answers("<later/>", "Later"))
        val row = checkNotNull(vault.records.row(draft))
        later.writing.write { later.records.take(vault.records, row, { it }) { it } }
        assertEquals("Later", later.records.open(draft).answers.title)
        assertEquals(1, later.files.list(draft).size)
        // Each store has its own keys, so both have to be open.
        vault.lock()
        assertFails(LOCKED) { later.records.take(vault.records, row.copy(id = "other"), { it }) { it } }
        assertNull(later.records.row("other"))
    }
}
