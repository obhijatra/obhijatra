// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.core.crypto.sha256
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.phone.TestIdentity
import io.github.obhijatra.app.sync.device.vault.FormSummary
import io.github.obhijatra.app.sync.device.vault.KeyQuestion
import io.github.obhijatra.app.sync.device.vault.Sealing
import io.github.obhijatra.app.sync.device.vault.assertFails
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** Who can open the records of an end-to-end encrypted form, and what the person is asked about it. */
class KeyHoldersTest {
    private val ana = TestIdentity.make()
    private val thief = TestIdentity.make()

    private fun encryption(mode: String, vararg recipients: TestIdentity) =
        """{"encryption":{"mode":"$mode","recipients":[${recipients.joinToString { "\"${it.recipient}\"" }}]}}"""

    /** A server with one form that only this holder can read, whose key the person has accepted. */
    private fun withForm(test: suspend Field.() -> Unit) = atWork({
        addForm("form-1", encryption("e2ee", ana))
    }) {
        accept()
        test()
    }

    /** The server names these holders from now on. */
    private suspend fun Field.name(mode: String, vararg recipients: TestIdentity) {
        server.addForm("form-1", encryption(mode, *recipients))
        sync()
    }

    private suspend fun Field.form(id: String = "form-1"): FormSummary = checkNotNull(vault.library.form(id))

    private val Field.lastPackage get() = server.packages.manifests().last()["package"].asText().orEmpty()

    /** Sends a record and tries to read it as each of them. */
    private suspend fun Field.readers(form: String = "form-1"): List<String> {
        record(form)
        sync()
        val all = mapOf("ana" to ana, "thief" to thief, "server" to server.identity)
        return all.filterValues { server.canOpen(lastPackage, it) }.keys.toList()
    }

    @Test
    fun `is asked before the first record, with the fingerprints that the key holder sees`() = atWork({
        addForm("form-1", encryption("e2ee", ana))
    }) {
        val bits = sha256(ana.recipient).chunked(2).joinToString("") { it.toInt(16).toString(2).padStart(8, '0') }
        val letters = bits.chunked(5).take(20).map { "abcdefghijklmnopqrstuvwxyz234567"[it.toInt(2)] }
        val shown = Sealing("e2ee", listOf(letters.chunked(4).joinToString(" ") { it.joinToString("") }))
        assertEquals(shown to shown, form().run { sealing to sealingChange })
        assertEquals(KeyQuestion.FIRST, form().question)
        // This is nothing new, so nobody is disturbed before they open the form.
        assertTrue(state.keysChanged.isEmpty())
        assertFails(Code.KEYS_NOT_ACCEPTED) { draft() }
        accept()
        assertEquals(shown to null, form().run { sealing to sealingChange })
        assertEquals(KeyQuestion.NOTHING, form().question)
        record()
        sync()
        assertEquals(listOf("sent"), states())
    }

    @Test
    fun `is asked before a draft is finished, if the form was not end-to-end encrypted before`() = atWork {
        val made = draft()
        name("e2ee", ana)
        assertFails(Code.KEYS_NOT_ACCEPTED) { engine.finalise(made.id) }
        assertEquals(listOf("draft"), states())
        accept()
        engine.finalise(made.id)
        sync()
        assertEquals(listOf("sent"), states())
        assertTrue("Rahima" in server.packages.openFor(lastPackage, ana).xml)
    }

    @Test
    fun `stays as it was when an end-to-end form names another key, until the person says yes`() = withForm {
        assertEquals(listOf("ana"), readers())
        assertEquals("e2ee", form().sealing.mode)
        assertTrue(state.keysChanged.isEmpty())

        name("e2ee", ana, thief)
        assertEquals(listOf("form-1"), state.keysChanged)
        val asked = form()
        val change = checkNotNull(asked.sealingChange)
        assertEquals("e2ee" to 2, change.mode to change.keys.size)
        assertEquals(asked.sealing.keys.single(), change.keys.first())
        assertEquals(KeyQuestion.KEYS, asked.question)
        // Work goes on meanwhile, sealed to those who were known, also after a restart.
        assertEquals(listOf("ana"), readers())
        reopen(unlock = true)
        assertEquals(listOf("ana"), readers())
        assertEquals(listOf("form-1"), state.keysChanged)

        accept()
        pass(1000)
        assertTrue(state.keysChanged.isEmpty())
        assertEquals(change to null, form().run { sealing to sealingChange })
        assertEquals(listOf("ana", "thief"), readers())
    }

    @Test
    fun `stays as it was when the key is replaced by another`() = withForm {
        name("e2ee", thief)
        assertEquals(KeyQuestion.KEYS, form().question)
        assertEquals(listOf("ana"), readers())
        accept()
        assertEquals(listOf("thief"), readers())
    }

    @Test
    fun `is asked about when the server wants to read the records itself`() = withForm {
        name("sealed", server.identity)
        val asked = form()
        assertEquals("e2ee" to KeyQuestion.OPENED, asked.sealing.mode to asked.question)
        assertEquals(Sealing("sealed", emptyList()), asked.sealingChange)
        assertEquals(listOf("form-1"), state.keysChanged)
        assertEquals(listOf("ana"), readers())
        accept()
        assertEquals(listOf("server"), readers())
    }

    @Test
    fun `is not agreed to for keys that the person has not seen`() = withForm {
        name("e2ee", ana, TestIdentity.make())
        val shown = checkNotNull(form().sealingChange)
        name("e2ee", ana, thief)
        assertFails(Code.NOT_COMPARED) { vault.library.acceptSealing("form-1", shown) }
        assertEquals(listOf("ana"), readers())
        // The change is taken back, and with it the question.
        name("e2ee", ana)
        assertTrue(state.keysChanged.isEmpty())
        assertEquals(KeyQuestion.NOTHING to null, form().run { question to sealingChange })
    }

    @Test
    fun `needs no question when somebody can no longer read, but one when they come back`() = withForm {
        name("e2ee", ana, thief)
        accept()
        name("e2ee", ana)
        assertTrue(state.keysChanged.isEmpty())
        assertEquals(listOf("ana"), readers())
        name("e2ee", ana, thief)
        assertEquals(KeyQuestion.KEYS, form().question)
        assertEquals(listOf("ana"), readers())
    }

    @Test
    fun `stays with those who were accepted when the server names nobody`() = withForm {
        for ((mode, question) in listOf("e2ee" to KeyQuestion.NONE_LEFT, "a later way" to KeyQuestion.NOTHING)) {
            name(mode)
            assertEquals("e2ee" to question, form().run { sealing.mode to this.question })
            assertNull(form().sealingChange)
            assertEquals(listOf("ana"), readers())
        }
        name("e2ee", ana)
        assertEquals(KeyQuestion.NOTHING, form().question)
        assertTrue(state.keysChanged.isEmpty())
    }

    @Test
    fun `is remembered when the form is deleted, comes back under another ID, or the store is gone`() = withForm {
        val made = draft()
        server.delete("form", "form-1")
        sync()
        // A draft is finished with the keys that were accepted ...
        engine.finalise(made.id)
        sync()
        assertTrue(server.canOpen(lastPackage, ana))
        // ... and a form of the same name does not begin afresh, whoever sends it.
        server.addForm("form-9", encryption("sealed"))
        server.startAgain()
        sync()
        assertEquals(KeyQuestion.OPENED, form("form-9").question)
        assertEquals(listOf("ana"), readers("form-9"))
        server.addForm("form-9", encryption("e2ee", ana))
        sync()
        assertEquals(KeyQuestion.NOTHING, form("form-9").question)
        // In another project it is another form.
        server.addForm("form-3", """{"project":"project-2"}""")
        sync()
        assertEquals(KeyQuestion.NOTHING, form("form-3").question)

        // The PIN is lost, and the same person joins again.
        join(account)
        assertEquals(KeyQuestion.NOTHING, form("form-9").question)
        server.addForm("form-9", encryption("e2ee", thief))
        sync()
        assertEquals(listOf("ana"), readers("form-9"))
        // Another person on this phone is asked for themselves.
        join()
        assertEquals(KeyQuestion.FIRST, form("form-9").question)
    }
}
