// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.vault.RecordSummary.State
import io.github.obhijatra.app.sync.device.vault.assertFails
import io.github.obhijatra.app.sync.device.vault.json
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** A record of a form that the restored server does not know. */
class UnknownFormTest {
    /** A record that was refused, on a phone that has joined the restored server again. */
    private fun afterRefusal(test: suspend Field.(old: String, made: Made) -> Unit) = atWork {
        val who = account
        line = noNetwork
        val made = record(files = mapOf("a.jpg" to "photo".utf8()))
        val old = person
        direct()
        server.restore(forms = false)
        sync()
        join(who)
        pass(MINUTES)
        test(old, made)
    }

    @Test
    fun `is kept, and goes by itself when the form is back in its project`() = afterRefusal { old, made ->
        assertEquals(1 to 1, state.unsent to state.attention)
        bringOver(old)
        assertEquals(State.ATTENTION to "unknown_form", summary(made.id).run { state to reason })
        // Neither another version nor another project is the same form.
        server.addForm("other", """{"version":"1"}""")
        server.addForm("elsewhere", """{"project":"project-2"}""")
        sync()
        assertEquals(State.ATTENTION, summary(made.id).state)
        server.addForm("form-9")
        sync()
        pass(MINUTES)
        assertEquals("form-9", server.packages.records[made.instance]?.form)
        assertEquals(devices.single(), senderOf(made))
        val sent = summary(made.id)
        assertEquals(State.SENT, sent.state)
        assertEquals("form-9" to "form-9-v1", sent.form to sent.version)
        assertEquals(listOf("photo"), received(made))
    }

    @Test
    fun `goes as the form that the person chooses when the project was made again too`() = afterRefusal { _, made ->
        assertTrue(engine.formChoices(made.id).isEmpty())
        server.put("project", "project-7", json("""{"name":"Health","description":"","colour":""}"""))
        server.addForm("form-7", """{"project":"project-7"}""")
        server.addForm("form-8", """{"project":"project-8","version":"1"}""")
        sync()
        val choice = engine.formChoices(made.id).single()
        assertEquals("form-7" to "Household visit", choice.form to choice.name)
        assertEquals("project-7" to "Health", choice.project to choice.projectName)
        assertEquals("2026122601", choice.version)
        assertFails(Code.NOT_FOUND) { engine.sendAs(made.id, "form-8") }
        engine.sendAs(made.id, "form-7")
        pass(MINUTES)
        assertEquals("form-7", server.packages.records[made.instance]?.form)
        assertTrue(outbox().isEmpty())
    }

    @Test
    fun `is tried once for each version, not for ever`() = afterRefusal { _, _ ->
        server.addForm("form-9")
        server.packages.reject = { "unknown_form" }
        repeat(2) { sync() }
        val before = server.packages.manifests().size
        repeat(2) { sync() }
        assertEquals(before, server.packages.manifests().size)
        assertEquals(1, state.attention)
        server.packages.reject = { null }
        server.addForm("form-9", """{"version_id":"form-9-v1b"}""")
        sync()
        pass(MINUTES)
        assertEquals(0 to 0, state.attention to state.unsent)
    }
}
