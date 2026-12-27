// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.text
import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.vault.RecordSummary
import io.github.obhijatra.app.sync.device.vault.addFile
import io.github.obhijatra.app.sync.device.vault.assertFails
import io.github.obhijatra.app.sync.device.vault.json
import kotlinx.serialization.json.jsonArray
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** Correcting a record that was finished: who may, what is sent again, and what the office decided. */
class EditsTest {
    private val photo = noise(200_000)

    /** The number of sealed files that came with the newest package. */
    private val Field.filesSent get() = server.packages.manifests().last().getValue("files").jsonArray.size

    private fun Field.filesOf(made: Made) =
        checkNotNull(server.packages.records[made.instance]).files.associate { it.name to it.bytes }

    private suspend fun Field.mayCorrect(made: Made) = summary(made.id).mayCorrect

    // ---- The files of a corrected record ----

    @Test
    fun `files are not sent again when the server has them`() = atWork {
        val first = record(files = mapOf("a.jpg" to photo, "b.jpg" to "the second".utf8()))
        sync()
        assertEquals(2, filesSent)
        val second = draft(corrects = first.id)
        // One photo is taken again, one is new, and one stays.
        for (name in listOf("b.jpg", "c.jpg")) vault.addFile(second.id, name, "new $name".utf8())
        engine.finalise(second.id)
        sync()
        assertEquals(2, filesSent)
        val third = record(corrects = second.id)
        sync()
        assertEquals(0, filesSent)
        for (made in listOf(second, third)) {
            val files = filesOf(made)
            assertEquals(setOf("a.jpg", "b.jpg", "c.jpg"), files.keys)
            assertArrayEquals(photo, files["a.jpg"])
            assertEquals("new b.jpg", text(files.getValue("b.jpg")))
            assertEquals("new c.jpg", text(files.getValue("c.jpg")))
        }
        assertEquals(listOf("sent", "sent", "sent"), states())
    }

    @Test
    fun `files go with it while the first record is not known to have arrived`() = atWork {
        line = noNetwork
        val first = record(files = mapOf("a.jpg" to "one".utf8()))
        val second = record(corrects = first.id)
        direct()
        sync()
        assertEquals(2, server.packages.manifests().size)
        assertEquals(1, filesSent)
        assertEquals("one", text(filesOf(second).getValue("a.jpg")))
    }

    @Test
    fun `files go with it when the server put the first aside, or cannot compare them`() = atWork({
        addForm("form-1")
        addForm("secret", """{"encryption":{"mode":"e2ee","recipients":["${identity.recipient}"]}}""")
    }) {
        accept("secret")
        server.packages.quarantine = { "late" }
        val first = record(files = mapOf("a.jpg" to "one".utf8()))
        sync()
        server.packages.quarantine = { null }
        record(corrects = first.id)
        sync()
        assertEquals(1, filesSent)

        val secret = record("secret", files = mapOf("a.jpg" to "one".utf8()))
        sync()
        record("secret", corrects = secret.id)
        sync()
        assertEquals(1, filesSent)
    }

    @Test
    fun `files go with it when the first record was for a key holder and the form no longer is`() = atWork({
        addForm("form-1", """{"encryption":{"mode":"e2ee","recipients":["${identity.recipient}"]}}""")
    }) {
        accept()
        val first = record(files = mapOf("a.jpg" to "one".utf8()))
        sync()
        server.addForm("form-1", """{"encryption":{"mode":"sealed"}}""")
        sync()
        accept()
        // The server can read the correction, but not the photo that came before.
        val second = record(corrects = first.id)
        sync()
        assertEquals(1, filesSent)
        assertEquals("one", text(filesOf(second).getValue("a.jpg")))
        record(corrects = second.id)
        sync()
        assertEquals(0, filesSent)
    }

    @Test
    fun `files go with it when it is sealed again after a refusal`() = atWork {
        val first = record(files = mapOf("a.jpg" to "one".utf8()))
        sync()
        server.packages.reject = { "bad_content" }
        val second = record(corrects = first.id)
        sync()
        val refused = summary(second.id)
        assertEquals(RecordSummary.State.ATTENTION to "bad_content", refused.state to refused.reason)
        server.packages.reject = { null }
        engine.retry(second.id)
        sync()
        assertEquals(1, filesSent)
        assertEquals("one", text(filesOf(second).getValue("a.jpg")))
    }

    // ---- Who may correct a record ----

    @Test
    fun `is said by the form, by the office for one record, and by the rights of the person`() = atWork({
        addForm("open")
        addForm("closed", """{"settings":{"auto_send":true,"keep_sent_days":30,"allow_edit_sent":false}}""")
    }) {
        val free = record("open")
        val fixed = record("closed")
        assertEquals(true to false, mayCorrect(free) to mayCorrect(fixed))
        sync()
        assertEquals(true to false, mayCorrect(free) to mayCorrect(fixed))
        assertFails(Code.EDIT_NOT_ALLOWED) { draft("closed", corrects = fixed.id) }

        // The office looks at both: it changed one itself, and sends the other one back.
        server.review(free.instance, "approved", """{"may_edit":false}""")
        server.review(fixed.instance, "has_issues", """{"may_edit":true,"note":"The age is missing"}""")
        sync()
        assertEquals("approved" to false, summary(free.id).run { review to mayCorrect })
        assertEquals(
            listOf("has_issues", "The age is missing", true, ""),
            summary(fixed.id).run { listOf(review, note, mayCorrect, correctedBy) }
        )

        server.put("project", "project-1", json("""{"name":"P","capabilities":["submission.edit"]}"""))
        sync()
        assertTrue(mayCorrect(free))
        // One correction at a time, and it does not count as a new record of a closed form.
        val better = draft("closed", corrects = fixed.id)
        assertEquals(false to better.id, summary(fixed.id).run { mayCorrect to correctedBy })
        assertFails(Code.EDIT_NOT_ALLOWED) { draft("closed", corrects = fixed.id) }
        vault.records.discard(better.id)
        assertTrue(mayCorrect(fixed))
        assertFails(Code.NOT_FOUND) { draft("open", corrects = "unknown") }
        val draft = draft("open")
        assertFails(Code.NOT_FOUND) { draft("open", corrects = draft.id) }
    }

    @Test
    fun `may do it once more when the server put the correction aside and asks again`() = atWork {
        val first = record()
        sync()
        server.packages.quarantine = { "edit_not_allowed" }
        val second = record(corrects = first.id)
        sync()
        val aside = summary(second.id)
        assertEquals(RecordSummary.State.SENT to "edit_not_allowed", aside.state to aside.reason)
        server.review(first.instance, "received", """{"may_edit":false}""")
        sync()
        assertFalse(mayCorrect(first))
        server.review(first.instance, "has_issues", """{"may_edit":true,"note":"Please look again"}""")
        sync()
        assertEquals(true to second.id, summary(first.id).run { mayCorrect to correctedBy })
        server.packages.quarantine = { null }
        val third = record(corrects = first.id)
        assertEquals(false to third.id, summary(first.id).run { mayCorrect to correctedBy })
        sync()
        assertEquals(first.instance, server.packages.records[third.instance]?.replaces)
        assertFalse(mayCorrect(first))
    }

    @Test
    fun `keeps a record that the office sent back until it is corrected`() = atWork({
        addForm("form-1", """{"settings":{"auto_send":true,"keep_sent_days":1,"allow_edit_sent":true}}""")
    }) {
        val back = record()
        val fine = record()
        sync()
        server.review(back.instance, "has_issues", """{"may_edit":true,"note":"Which village?"}""")
        server.review(fine.instance, "approved")
        sync()

        /** What is left after three days in a drawer. */
        suspend fun left(): List<String> {
            close()
            pass(3 * DAYS)
            openAgain(unlock = true)
            sync()
            return vault.records.list(RecordSummary.State.SENT).map { it.id }
        }
        assertEquals(listOf(back.id), left())
        record(corrects = back.id)
        sync()
        // The correction is what counts now.
        server.delete("submission", server.packages.itemOf(back.instance))
        sync()
        assertEquals(emptyList<String>(), left())
    }
}
