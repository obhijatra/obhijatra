// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.core.crypto.uuid
import io.github.obhijatra.app.sync.device.phone.TestIdentity
import io.github.obhijatra.app.sync.device.vault.Answers
import io.github.obhijatra.app.sync.device.vault.NewDraft
import org.junit.Assert.assertEquals
import org.junit.Test

/**
 * Somebody has taken over the server and wants to read records that were begun for a key holder only. Under the ID of
 * the form it sends one of another name, for which nobody has accepted any keys, and says that it may open the
 * records. An honest server never gives a form another name once it is published.
 */
class TakenOverServerTest {
    private val ana = TestIdentity.make()
    private val settings = """"settings":{"auto_send":true,"keep_sent_days":30,"allow_edit_sent":true}"""
    private val renamed = """{"xml_form_id":"other","encryption":{"mode":"sealed"},$settings}"""

    private fun withForm(test: suspend Field.() -> Unit) = atWork({
        val encryption = """"encryption":{"mode":"e2ee","recipients":["${ana.recipient}"]}"""
        addForm("form-1", """{$encryption,$settings}""")
    }) {
        accept()
        test()
    }

    private suspend fun Field.takeOver() {
        server.addForm("form-1", renamed)
        sync()
    }

    /** Who can read the last record that was sent. */
    private suspend fun Field.readers(): List<String> {
        sync()
        val last = server.packages.manifests().last()["package"].asText().orEmpty()
        return mapOf("ana" to ana, "server" to server.identity).filterValues { server.canOpen(last, it) }.keys.toList()
    }

    @Test
    fun `cannot read a draft`() = withForm {
        val made = draft()
        takeOver()
        assertEquals("e2ee", vault.records.sealing(made.id)?.mode)
        engine.finalise(made.id)
        assertEquals(listOf("ana"), readers())
    }

    @Test
    fun `cannot read what somebody writes who had the form open`() = withForm {
        val open = checkNotNull(checkNotNull(vault.library.begin("form-1")).open)
        takeOver()
        val answers = Answers("<data><name>Rahima</name></data>", "Rahima")
        val draft = vault.records.create(NewDraft("form-1", open.version, "uuid:${uuid()}", answers, begun = open))
        open.close()
        engine.finalise(draft)
        assertEquals(listOf("ana"), readers())
    }

    @Test
    fun `cannot read a record that it refuses and that is sent again`() = withForm {
        server.packages.reject = { "too_large" }
        val made = record()
        sync()
        takeOver()
        server.packages.reject = { null }
        engine.retry(made.id)
        assertEquals(listOf("ana"), readers())
        assertEquals(2, server.packages.manifests().size)
    }

    @Test
    fun `cannot read a correction, nor the correction of that`() = withForm {
        val first = record()
        sync()
        takeOver()
        val second = record(corrects = first.id)
        assertEquals(listOf("ana"), readers())
        assertEquals("e2ee", vault.records.sealing(second.id)?.mode)
        record(corrects = second.id)
        assertEquals(listOf("ana"), readers())
    }

    @Test
    fun `cannot read a draft whose version it sends again under the other name before it deletes the form`() =
        withForm {
            val made = draft()
            takeOver()
            server.delete("form", "form-1")
            sync()
            engine.finalise(made.id)
            assertEquals(listOf("ana"), readers())
        }

    @Test
    fun `cannot read a draft that was brought over to a new enrolment`() = withForm {
        val made = draft()
        val old = person
        join(account)
        takeOver()
        bringOver(old)
        engine.finalise(made.id)
        assertEquals(listOf("ana"), readers())
    }

    @Test
    fun `an honest change counts for a draft once the person has agreed`() = withForm {
        val made = draft()
        server.addForm("form-1", """{"encryption":{"mode":"sealed"},$settings}""")
        sync()
        assertEquals("e2ee", vault.records.sealing(made.id)?.mode)
        accept()
        assertEquals("sealed", vault.records.sealing(made.id)?.mode)
        engine.finalise(made.id)
        assertEquals(listOf("server"), readers())
    }
}
