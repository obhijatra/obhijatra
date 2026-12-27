// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.core.crypto.fingerprintOf
import io.github.obhijatra.app.core.crypto.parseStrictObject
import io.github.obhijatra.app.core.crypto.sha256
import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.sync.device.DeviceError.Code.FORM_CLOSED
import io.github.obhijatra.app.sync.device.DeviceError.Code.FORM_NOT_READY
import io.github.obhijatra.app.sync.device.DeviceError.Code.KEYS_NOT_ACCEPTED
import io.github.obhijatra.app.sync.device.DeviceError.Code.NOT_COMPARED
import io.github.obhijatra.app.sync.device.DeviceError.Code.UPDATE_NEEDED
import io.github.obhijatra.app.sync.device.phone.TestIdentity
import io.github.obhijatra.app.sync.device.sync.ItemKind
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class LibraryTest {
    private suspend fun Vault.form(id: String = "form-1") = checkNotNull(library.form(id))

    // ---- Forms and their files ----

    @Test
    fun `a form can be filled in when everything it needs is here`() = onPhone {
        val photo = madeUp(1000)
        val (xform, hash) = "<h:html/>" to vault.addLibraryFile(photo)
        vault.library.tidy()
        assertNull(vault.files.get(vault.files.idFor(hash)))
        val attachments = """{"attachments":[{"name":"Tree.png","type":"image/png","sha256":"$hash","size":1000},
            {"name":"people.csv","list":"list-1"}]}"""
        vault.addForm("form-1", xform, attachments)
        assertEquals(null to 1000L, vault.form().run { ready to missing })
        assertEquals(listOf(NeededFile(hash, 1000, "image/png", "Tree.png")), vault.library.missingFiles())
        assertFails(FORM_NOT_READY) { vault.library.attachment("form-1-v1", "tree.png") }

        assertEquals(hash, vault.addLibraryFile(photo))
        // The rows of the list may still be on their way.
        assertEquals(null to 0L, vault.form().run { ready to missing })
        vault.putObject("list", "list-1", listData)
        assertNull(vault.form().ready)
        vault.pull(Pulled(mapOf("list-1" to listOf(PulledRow("1", "1", "One", 1, mapOf("age" to "5"))))))
        assertNull(vault.form().ready)
        vault.db.write { tx -> Meta.pull.put(tx, checkNotNull(Meta.pull.get(tx)).copy(whole = true)) }
        assertEquals("form-1-v1", vault.form().ready)

        assertEquals(xform, vault.library.xform("form-1-v1"))
        val stored = checkNotNull(vault.library.attachment("form-1-v1", "TREE.png")).use { it.readBytes() }
        assertTrue(photo.contentEquals(stored))
        val csv = checkNotNull(vault.library.attachment("form-1-v1", "people.csv")).use { it.readBytes() }
        assertTrue("\r\n1,One,1,1," in csv.decodeToString())
        assertNull(vault.library.attachment("form-1-v1", "other.png"))
        assertNull(vault.library.attachment("unknown", "Tree.png"))
        assertFails(FORM_NOT_READY) { vault.library.xform("unknown") }
    }

    @Test
    fun `the version before is used until the newest one is here, and then goes with its files`() = onPhone {
        vault.addForm("form-1", "<one/>")
        val draft = vault.newDraft(version = "form-1-v1")
        val second = formData(
            """{"version_id":"v2","version":"2","xform":{"sha256":"${sha256("<two/>")}","size":6}}"""
        )
        vault.addForm("form-1", second)
        assertEquals("form-1-v1" to 6L, vault.form().run { ready to missing })
        vault.library.tidy()
        assertEquals("<one/>", vault.library.xform("form-1-v1"))
        vault.addLibraryFile("<two/>".utf8())
        assertEquals("v2" to "2", vault.form().run { ready to item.version })
        // A record was filled with the old one.
        vault.library.tidy()
        assertEquals("form-1-v1", vault.library.version("form-1-v1")?.versionId)
        assertEquals("<one/>", vault.library.xform("form-1-v1"))
        vault.records.discard(draft)
        vault.library.tidy()
        assertNull(vault.library.version("form-1-v1"))
        assertNull(vault.files.get(vault.files.idFor(sha256("<one/>"))))
        assertEquals("<two/>", vault.library.xform("v2"))
    }

    @Test
    fun `forms are listed by name`() = onPhone {
        for ((id, name) in listOf("a" to "Water", "b" to "births", "c" to "Crops")) {
            vault.addForm(id, formData("""{"name":"$name","version_id":"$id"}"""))
        }
        assertEquals(listOf("births", "Crops", "Water"), vault.library.forms().map { it.item.name })
        assertEquals(listOf("b", "c", "a"), vault.library.forms().map { it.id })
        assertNull(vault.library.form("d"))
    }

    // ---- Who can open the records ----

    private val holder = TestIdentity.make()
    private val second = TestIdentity.make()

    private fun sealedFor(vararg keys: TestIdentity) = formData(
        """{"encryption":{"mode":"e2ee","recipients":[${keys.joinToString { "\"${it.recipient}\"" }}]}}"""
    )

    private suspend fun Vault.sealing() = library.sealing(form().item)

    private suspend fun Vault.accept() = library.acceptSealing("form-1", checkNotNull(form().sealingChange))

    @Test
    fun `an ordinary form is sealed for the site`() = onPhone {
        vault.addForm()
        assertEquals(SealFor("sealed", listOf(siteIdentity.recipient)), vault.sealing())
        val form = vault.form()
        assertEquals(Sealing("sealed", emptyList()), form.sealing)
        assertEquals(KeyQuestion.NOTHING to null, form.run { question to sealingChange })
        vault.addForm(data = formData("""{"encryption":{"mode":"something new"}}"""))
        assertFails(UPDATE_NEEDED) { vault.sealing() }
        assertFails(UPDATE_NEEDED) { vault.newDraft() }
    }

    @Test
    fun `the keys of an end-to-end encrypted form have to be accepted first`() = onPhone {
        vault.addForm(data = sealedFor(holder))
        val asked = vault.form()
        assertEquals(KeyQuestion.FIRST, asked.question)
        assertEquals(Sealing("e2ee", listOf(fingerprintOf(holder.recipient))), asked.sealingChange)
        assertFails(KEYS_NOT_ACCEPTED) { vault.newDraft() }
        // Meanwhile the server names others: what the person compared does not count for those.
        vault.addForm(data = sealedFor(holder, second))
        assertFails(NOT_COMPARED) { vault.library.acceptSealing("form-1", checkNotNull(asked.sealingChange)) }
        vault.addForm(data = sealedFor(holder))
        vault.accept()
        assertEquals(KeyQuestion.NOTHING to null, vault.form().run { question to sealingChange })
        assertEquals(SealFor("e2ee", listOf(holder.recipient)), vault.sealing())
        val p = vault.finish(vault.newDraft())
        val sealed = vault.outbox.read(p, 0, 0, p.parts[0].size.toInt())
        val content = parseStrictObject(holder.open(sealed))
        assertEquals("<data><name>Rahima</name></data>", content["instance"].asText())
        assertTrue(runCatching { siteIdentity.open(sealed) }.isFailure)
        assertEquals("e2ee", p.mode)
    }

    @Test
    fun `a server cannot slip in a key, take the encryption away, or have a lost key back`() = onPhone {
        vault.addForm(data = sealedFor(holder))
        vault.accept()
        vault.addForm(data = sealedFor(holder, second))
        assertEquals(KeyQuestion.KEYS, vault.form().question)
        assertEquals(listOf(holder.recipient), vault.sealing().recipients)
        vault.addForm()
        assertEquals(KeyQuestion.OPENED to "e2ee", vault.form().run { question to sealing.mode })
        assertEquals(listOf(holder.recipient), vault.sealing().recipients)
        // The form comes back under another ID, or after the person's store is gone.
        vault.addForm("form-9", sealedFor(second))
        assertEquals(KeyQuestion.KEYS, vault.form("form-9").question)

        vault.addForm(data = sealedFor(holder, second))
        vault.accept()
        vault.addForm(data = sealedFor(second))
        assertEquals(KeyQuestion.NOTHING, vault.form().question)
        assertEquals(listOf(second.recipient), vault.sealing().recipients)
        vault.library.trust.noteTaken(vault.form().item)
        // If it ever comes back, it is a new one.
        vault.addForm(data = sealedFor(holder, second))
        assertEquals(KeyQuestion.KEYS, vault.form().question)
        vault.addForm(data = sealedFor())
        assertEquals(KeyQuestion.NONE_LEFT to null, vault.form().run { question to sealingChange })
        assertEquals(listOf(second.recipient), vault.sealing().recipients)
        // Only the person can trust the server again.
        vault.addForm()
        vault.accept()
        assertEquals("sealed" to KeyQuestion.NOTHING, vault.form().run { sealing.mode to question })
        assertEquals("sealed", vault.sealing().mode)
    }

    @Test
    fun `a form that names no usable key cannot be filled in`() = onPhone {
        vault.addForm(data = formData("""{"encryption":{"mode":"e2ee","recipients":["age1pq1nonsense"]}}"""))
        assertEquals(KeyQuestion.NONE_LEFT, vault.form().question)
        assertFails(FORM_NOT_READY) { vault.newDraft() }
        assertFails(NOT_COMPARED) { vault.library.acceptSealing("form-1", Sealing("e2ee", emptyList())) }
        assertFails(NOT_COMPARED) { vault.library.acceptSealing("unknown", Sealing("e2ee", emptyList())) }
    }

    @Test
    fun `what a person accepted goes along to a later enrolment, and is forgotten with the last one`() = onPhone {
        vault.addForm(data = sealedFor(holder))
        vault.accept()
        val item = vault.form().item
        val first = row()
        val later = store.vault(store.addPerson("person-2"))
        assertNull(later.library.trust.decide(item).accepted)
        later.library.trust.takeOver(first)
        assertEquals(listOf(holder.recipient), later.library.trust.decide(item).accepted)
        // Two stores of one account share what was accepted until the last of them is gone.
        val twin = store.vault(store.addPerson("person-1") { it.copy(account = first.account) })
        assertEquals(listOf(holder.recipient), twin.library.trust.decide(item).accepted)
        vault.library.trust.forget()
        assertEquals(listOf(holder.recipient), twin.library.trust.decide(item).accepted)
        vault.forgetKeys()
        twin.library.trust.forget()
        assertNull(twin.library.trust.decide(item).accepted)
        assertEquals(listOf(holder.recipient), later.library.trust.decide(item).accepted)
    }

    @Test
    fun `a record is sealed as its form is now, whatever became of the form`() = onPhone {
        vault.addForm()
        val draft = vault.newDraft()
        val filled = checkNotNull(vault.library.version("version-1"))
        assertEquals("form-1", vault.library.formNow("form-1", "version-1")?.id)
        vault.pull(Pulled(gone = listOf("form" to "form-1")))
        assertEquals(filled, vault.library.formNow("form-1", "version-1"))
        assertFails(FORM_CLOSED) { vault.newDraft() }
        vault.putObject("form", "form-2", sealedFor(holder))
        assertEquals("form-2", vault.library.formNow("form-1", "version-1")?.id)
        assertFails(KEYS_NOT_ACCEPTED) { vault.finish(draft) }
        assertNull(vault.library.formNow("form-1", "unknown"))
    }

    // ---- The rest ----

    @Test
    fun `messages are unread until they are opened`() = onPhone {
        vault.putObject("message", "a", json("""{"title":"One","body":"Hello","from":"Office","at":5}"""))
        vault.putObject("message", "b", json("""{"title":"Two","body":"","from":"","at":6}"""))
        assertEquals(setOf("a", "b"), vault.library.unread())
        vault.library.markRead("a")
        vault.library.markRead("unknown")
        assertEquals(setOf("b"), vault.library.unread())
        val message = checkNotNull(vault.library.one(ItemKind.MESSAGE, "a"))
        assertEquals(listOf("One", "Hello", "Office", 5L), message.run { listOf(title, body, from, at) })
        assertEquals(2, vault.library.all(ItemKind.MESSAGE).size)
    }

    @Test
    fun `settings are kept as they were given`() = onPhone {
        assertNull(vault.library.setting("text-size"))
        vault.library.setSetting("text-size", "\u09ac\u09dc \"1.3\"\n")
        assertEquals("\u09ac\u09dc \"1.3\"\n", reopen().library.setting("text-size"))
        assertEquals(false, vault.wifiOnly())
        vault.setWifiOnly(true)
        // It counts while the store is locked.
        assertEquals(true, reopen(unlock = false).wifiOnly())
    }
}
