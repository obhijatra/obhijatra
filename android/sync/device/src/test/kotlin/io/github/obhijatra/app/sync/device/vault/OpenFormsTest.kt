// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.core.crypto.sha256
import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.core.crypto.uuid
import io.github.obhijatra.app.sync.device.DeviceError.Code.EDIT_NOT_ALLOWED
import io.github.obhijatra.app.sync.device.DeviceError.Code.FORM_CLOSED
import io.github.obhijatra.app.sync.device.DeviceError.Code.FORM_NOT_READY
import io.github.obhijatra.app.sync.device.DeviceError.Code.KEYS_NOT_ACCEPTED
import io.github.obhijatra.app.sync.device.DeviceError.Code.NOT_FOUND
import io.github.obhijatra.app.sync.device.phone.TestIdentity
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** Somebody has a form open and has not answered anything yet, and meanwhile the office changes something. */
class OpenFormsTest {
    private val answers = Answers("<data><name>Rahima</name></data>", "Rahima")

    private suspend fun Vault.begin(): OpenForm = checkNotNull(checkNotNull(library.begin("form-1")).open)

    private suspend fun Vault.answer(open: OpenForm, corrects: String? = null): String =
        records.create(NewDraft("form-1", open.version, "uuid:${uuid()}", answers, corrects, open))

    /** A newer version has come with all its files, and nothing needs the one before. */
    private suspend fun Vault.bringSecond() {
        val xform = "<two/>".utf8()
        addLibraryFile(xform)
        val file = """{"version_id":"v2","version":"2","xform":{"sha256":"${sha256(xform)}","size":${xform.size}}}"""
        addForm("form-1", formData(file))
        library.tidy()
    }

    @Test
    fun `its version stays until it is closed`() = onPhone {
        vault.addForm("form-1", "<one/>")
        val open = vault.begin()
        val other = vault.begin()
        assertEquals("form-1-v1", open.version)
        vault.bringSecond()
        assertEquals("v2", vault.library.form("form-1")?.ready)
        assertEquals("<one/>", vault.library.xform("form-1-v1"))
        val draft = vault.answer(open)
        assertEquals("form-1-v1", vault.records.row(draft)?.version)
        vault.records.discard(draft)
        // Closed twice, it does not let go of what somebody else has open.
        repeat(2) { open.close() }
        vault.library.tidy()
        assertNotNull(vault.library.version("form-1-v1"))
        other.close()
        vault.library.tidy()
        assertNull(vault.library.version("form-1-v1"))
        assertFails(FORM_NOT_READY) { vault.newDraft(version = "form-1-v1") }
    }

    @Test
    fun `there is nothing to hold of a form that is not here`() = onPhone {
        assertNull(vault.library.begin("form-1"))
        vault.addForm()
        assertNull(checkNotNull(vault.library.begin("form-1")).open)
    }

    @Test
    fun `whoever has begun may keep the record, whatever the office changes`() = onPhone {
        val key = TestIdentity.make().recipient
        val changes = mapOf(
            FORM_CLOSED to suspend { vault.putObject("form", "form-1", formData("""{"state":"closing"}""")) },
            KEYS_NOT_ACCEPTED to suspend {
                val sealed = """{"encryption":{"mode":"e2ee","recipients":["$key"]}}"""
                vault.putObject("form", "form-1", formData(sealed))
            }
        )
        for ((why, change) in changes) {
            vault.addForm("form-1", "<one/>")
            val open = vault.begin()
            change()
            assertFails(why) { vault.newDraft(version = "form-1-v1") }
            val draft = vault.answer(open)
            assertEquals("Rahima", vault.records.open(draft).answers.title)
            // The next one is a new one again.
            open.close()
            assertFails(why) { vault.answer(open) }
        }
    }

    @Test
    fun `the record that somebody is about to correct stays while they have it open`() = onPhone {
        vault.addForm("form-1", "<one/>", MAY_EDIT)
        val first = vault.newDraft(version = "form-1-v1")
        vault.received(vault.finish(first))
        val open = vault.records.toCorrect(first)
        phone.setClock(31 * 24 * 3_600_000L)
        vault.records.purge()
        assertNotNull(vault.records.row(first))
        // Whoever has begun a correction may keep it as well.
        vault.putObject("form", "form-1", formData())
        assertFails(EDIT_NOT_ALLOWED) { vault.newDraft(version = "form-1-v1", corrects = first) }
        val second = vault.answer(open, corrects = first)
        assertTrue(vault.records.open(second).summary.replaces.isNotEmpty())
        open.close()
        vault.records.purge()
        assertNull(vault.records.row(first))
        assertFails(NOT_FOUND) { vault.records.toCorrect(first) }
        assertFails(NOT_FOUND) { vault.records.toCorrect(second) }
        assertFalse(vault.library.isHeld("form-1-v1"))
    }

    @Test
    fun `sent records go while their form is open, except the one that is to be corrected`() = onPhone {
        vault.addForm("form-1", "<one/>", MAY_EDIT)
        val sent = List(3) { vault.newDraft(version = "form-1-v1").also { vault.received(vault.finish(it)) } }
        val new = vault.begin()
        // Opened twice, it stays until nobody has it open any more.
        val corrections = List(2) { vault.records.toCorrect(sent[1]) }
        phone.setClock(31 * 24 * 3_600_000L)
        vault.records.purge()
        assertEquals(listOf(null, sent[1], null), sent.map { vault.records.row(it)?.id })
        corrections[0].close()
        vault.records.purge()
        assertNotNull(vault.records.row(sent[1]))
        corrections[1].close()
        vault.records.purge()
        assertNull(vault.records.row(sent[1]))
        assertTrue(vault.library.isHeld("form-1-v1"))
        new.close()
    }
}
