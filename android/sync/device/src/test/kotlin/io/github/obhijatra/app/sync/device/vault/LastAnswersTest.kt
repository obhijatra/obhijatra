// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.sync.device.phone.TestIdentity
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/** Who may learn from the next record what the last one said. */
class LastAnswersTest {
    private val ana = TestIdentity.make().recipient
    private val bina = TestIdentity.make().recipient
    private val said = "<data><name>Rahima</name></data>"

    private fun forHolders(vararg keys: String) =
        """{"encryption":{"mode":"e2ee","recipients":[${keys.joinToString { "\"$it\"" }}]}}"""

    /** What the server says about the form from now on, and what the person agrees to. */
    private suspend fun Vault.become(change: String, accept: Boolean = true) {
        addForm("form-1", formData(change))
        library.trust.noteTaken(checkNotNull(library.form("form-1")).item)
        val asked = library.form("form-1")?.sealingChange
        if (accept && asked != null) library.acceptSealing("form-1", asked)
    }

    private suspend fun Vault.finishLast() = finish(newDraft(xml = said)).also { lastAnswers.keep(it.record) }

    private suspend fun Vault.last() = lastAnswers.of(checkNotNull(library.form("form-1")))

    @Test
    fun `from records that the server can read everybody may`() = onPhone {
        vault.become("{}")
        assertNull(vault.last())
        vault.finishLast()
        assertEquals(said, vault.last())
        vault.become(forHolders(ana))
        assertEquals(said, vault.last())
    }

    @Test
    fun `from records for key holders only those may who could open them`() = onPhone {
        vault.become(forHolders(ana, bina))
        vault.finishLast()
        assertEquals(said, vault.last())
        // A key was taken away: nobody learns anything who could not know it already.
        vault.become(forHolders(ana))
        assertEquals(said, vault.last())
        vault.finishLast()
        // As long as the person has not agreed, records go on being sealed for the first key alone.
        vault.become(forHolders(ana, bina), accept = false)
        assertEquals(said, vault.last())
        vault.become(forHolders(ana, bina))
        assertNull(vault.last())
        vault.finishLast()
        assertEquals(said, vault.last())
        vault.become("{}")
        assertNull(vault.last())
        // The server names no key at all, and could name its own at the end.
        vault.become(forHolders(), accept = false)
        assertNull(vault.last())
    }

    @Test
    fun `another form under the same ID gets nothing`() = onPhone {
        vault.become("{}")
        vault.finishLast()
        vault.become("""{"xml_form_id":"other"}""")
        assertNull(vault.last())
        vault.become("""{"project":"project-2"}""")
        assertNull(vault.last())
        vault.become("""{"version_id":"version-2"}""")
        assertEquals(said, vault.last())
    }

    @Test
    fun `they go when the person or the office does not need them any more`() = onPhone {
        vault.become("{}")
        vault.addForm("form-2")
        val second = vault.finish(vault.newDraft("form-2"))
        vault.finishLast()
        vault.lastAnswers.keep(second.record)
        vault.library.setSetting("language|form-1", "English")
        vault.lastAnswers.forget("form-2")
        vault.library.tidy()
        assertEquals(listOf(said, null, "English"), vault.settings())
        vault.pull(Pulled(gone = listOf("form" to "form-1")))
        vault.library.tidy()
        assertEquals(listOf(null, null, "English"), vault.settings())
    }

    private suspend fun Vault.settings() = listOf("last|form-1", "last|form-2", "language|form-1").map { name ->
        library.setting(name)?.let { if (said in it) said else it }
    }

    @Test
    fun `what an earlier version of the app kept without a word about its readers is not used`() = onPhone {
        vault.become("{}")
        vault.library.setSetting("last|form-1", said)
        assertNull(vault.last())
    }
}
