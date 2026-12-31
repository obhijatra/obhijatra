// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.fill

import io.github.obhijatra.app.sync.device.phone.PhoneFault
import io.github.obhijatra.app.sync.device.phone.TestIdentity
import java.time.Duration
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** What becomes of the answers of the last record, with which some forms begin the next one. */
internal class LastAnswersTest : FillTest() {
    private val holder = TestIdentity.make().recipient
    private val forHolder = """{"encryption":{"mode":"e2ee","recipients":["$holder"]}}"""

    /** The same form to look at, but it copies the last village into a field that is on no page. */
    private val curious = Forms.plain()
        .replace("<said/>", "<said/><copied/>")
        .replace(Regex("<bind nodeset=\"/data/said\""), "<bind nodeset=\"/data/copied\" type=\"string\"/>\$0")
        .replaceFirst(
            "<setvalue ",
            """<setvalue event="odk-instance-first-load" ref="/data/copied"
                value="instance('last-saved')/data/village"/><setvalue """
        )

    private fun fill(village: String, begun: String = "") {
        val place = Shown(Task.New("form-1"), village).arrive()
        place.onScreen {
            answer("A secret word", "hush")
            sees("Village")
            if (begun.isNotEmpty()) sees(begun)
            type("Village", village)
            pass("Village")
            answer("What was said", "All is well.")
            finish()
        }
        place.close()
    }

    private fun accept() = wait {
        vault.library.acceptSealing("form-1", checkNotNull(vault.library.form("form-1")?.sealingChange))
    }

    private fun received() = app.server.packages.records.values.last().xml

    @Test
    fun `a form that copies the last answers in secret gets none that only a key holder could read`() {
        join(publish(change = forHolder, xform = Forms.plain()))
        accept()
        fill("Palm Bend")
        sync()
        // Somebody has taken over the server. The phone asks nothing, as this is another form.
        publish(
            change = """{"xml_form_id":"other","version_id":"form-1-v2","encryption":{"mode":"sealed"}}""",
            xform = curious
        )()
        sync()
        fill("Old Bridge")
        sync()
        assertTrue(received(), "Old Bridge" in received())
        assertFalse(received(), "Palm Bend" in received())
    }

    @Test
    fun `whoever lets the server read new records does not give it the last one`() {
        join(publish(change = forHolder, xform = curious))
        accept()
        fill("Palm Bend")
        fill("Mango Lane", begun = "Palm Bend")
        publish(change = """{"encryption":{"mode":"sealed"}}""", xform = curious)()
        sync()
        accept()
        fill("Old Bridge")
        sync()
        assertTrue(received(), "Old Bridge" in received())
        assertFalse(received(), "Mango Lane" in received())
        // From one record to the next that the server reads as well, they go on.
        fill("North End", begun = "Old Bridge")
        sync()
        assertTrue(received(), "<copied>Old Bridge</copied>" in received())
    }

    @Test
    fun `nothing of a sent record stays when the office wants it so`() {
        val settings = """{"settings":{"auto_send":true,"keep_sent_days":0,"allow_edit_sent":false}}"""
        val plain = Forms.plain().replace(Regex("""<setvalue [^>]*/>|<instance id="last-saved"[^>]*/>"""), "")
        join(publish(change = settings, xform = Forms.plain()))
        fill("Palm Bend")
        assertTrue("Palm Bend" in kept())
        // A later version does not begin with the last answers any more.
        publish(change = settings.replaceFirst("{", """{"version_id":"form-1-v2","""), xform = plain)()
        repeat(2) { sync() }
        fill("Old Bridge")
        assertEquals("", kept())
        sync()
        // The phone looks for copies to delete once an hour.
        app.phone.sleep(Duration.ofHours(2).toMillis())
        sync()
        assertEquals(0, finished().size)
    }

    @Test
    fun `the last answers go with their form`() {
        join(publish(xform = Forms.plain()), publish("form-2", xform = Forms.plain("form-2")))
        fill("Palm Bend")
        sync()
        app.server.delete("form", "form-2")
        sync()
        assertTrue("Palm Bend" in kept())
        app.server.delete("form", "form-1")
        sync()
        assertEquals("", kept())
    }

    @Test
    fun `a disk that is full by then keeps nobody from finishing`() {
        join(publish(xform = Forms.plain()))
        fill("Palm Bend")
        sync()
        Shown(Task.New("form-1")).arrive().onScreen {
            pass("A secret word")
            answer("Village", "Old Bridge")
            answer("What was said", "All is well.")
            until("Saving") { Place.of(drafts().single().answers.place).at == null }
            // The answers are sealed, the draft becomes a finished record, and then this.
            strike(3, PhoneFault.Code.STORAGE_FULL)
            finish()
            assertTrue(hasStruck)
        }
        relieve()
        sync()
        assertTrue(received(), "Old Bridge" in received())
        assertTrue("Palm Bend" in kept())
    }

    private fun kept(): String = wait { vault.library.setting("last|form-1") }.orEmpty()
}
