// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.Kind
import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.core.crypto.asWhole
import io.github.obhijatra.app.core.crypto.jwk
import io.github.obhijatra.app.core.crypto.sha256
import io.github.obhijatra.app.core.crypto.signedHash
import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.core.crypto.verify
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.vault.Answers
import io.github.obhijatra.app.sync.device.vault.PackageRow
import io.github.obhijatra.app.sync.device.vault.Tables
import io.github.obhijatra.app.sync.device.vault.assertFails
import kotlinx.coroutines.launch
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonArray
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** Finishing a record: how it becomes a package. */
class PackingTest {
    private suspend fun Field.manifestOf(p: PackageRow): JsonObject {
        val key = checkNotNull(phone.keys.signingKey(checkNotNull(row().recordKey))).jwk
        return checkNotNull(verify(p.manifest, Kind.PACKAGE, key))
    }

    @Test
    fun `makes a package that only the server can open, and that says nothing about its content`() = atWork {
        line = noNetwork
        val photo = noise(300_000)
        val files = mapOf("b.jpg" to photo, "a.jpg" to "small".utf8(), "unused.jpg" to "left out".utf8())
        val made = draft(files = files) { "<data><name>রহিমা</name></data>" }
        val seen = mutableListOf<Double>()
        engine.finalise(made.id, listOf("b.jpg", "a.jpg")) { done, total -> seen += done.toDouble() / total }
        assertEquals(1.0, seen.last(), 0.0)
        assertEquals(seen.sorted(), seen)

        val manifest = manifestOf(outbox().single())
        val me = row()
        val expected = mapOf(
            "site" to server.id,
            "kind" to "submission",
            "device" to me.device,
            "account" to me.account,
            "prev" to "",
            "form" to "form-1",
            "version" to "form-1-v1",
            "instance" to made.instance,
            "mode" to "sealed"
        )
        assertEquals(expected, expected.mapValues { (name, _) -> manifest[name].asText() })
        assertEquals(1L, manifest["seq"].asWhole())
        assertFalse("replaces" in manifest)
        assertFalse(Regex("jpg|রহিমা|Rahima").containsMatchIn(manifest.toString()))
        assertEquals(2, manifest.getValue("files").jsonArray.size)
        assertEquals(listOf("waiting"), states())

        direct()
        sync()
        val got = server.packages.records.getValue(made.instance)
        assertEquals("<data><name>রহিমা</name></data>", got.xml)
        assertEquals(
            listOf("android", "0.1.0", "bn"),
            listOf("app", "version", "language").map { got.client[it].asText() }
        )
        assertTrue(got.client["timezone"].asText().orEmpty().isNotEmpty())
        assertEquals(
            listOf(listOf("b.jpg", "image/jpeg", sha256(photo)), listOf("a.jpg", "image/jpeg", sha256("small"))),
            got.files.map { listOf(it.name, it.type, sha256(it.bytes)) }
        )
        assertEquals(listOf("sent"), states())
        assertEquals(0, outbox().size)
        assertEquals(0, vault.db.read { Tables.sealed.files(it) }.size)
    }

    private fun named(id: String, before: String = ""): String {
        val older = if (before.isEmpty()) "" else "<deprecatedID>$before</deprecatedID>"
        return "<data><name>Asha</name><meta><instanceID>$id</instanceID>$older</meta></data>"
    }

    @Test
    fun `sends a record under the ID that it has at the end, which a form can work out`() = atWork {
        val first = draft { named("uuid:at-first") }
        engine.finalise(first.id, answers = Answers(named("uuid:asha"), "Asha"))
        sync()
        val second = draft(corrects = first.id) { named("uuid:at-first", "uuid:asha") }
        engine.finalise(second.id, answers = Answers(named("uuid:asha-2", "uuid:asha"), "Asha"))
        sync()
        assertEquals(listOf("uuid:asha", "uuid:asha-2"), server.packages.stored)
        assertEquals(listOf("sent", "sent"), states())
        val summary = summary(second.id)
        assertEquals(listOf("uuid:asha", ""), listOf(summary.replaces, summary.reason))
    }

    @Test
    fun `links packages in a chain`() = atWork {
        line = noNetwork
        // Two at the same moment, and one after the app was closed.
        val drafts = listOf(draft(), draft())
        drafts.map { test.launch { engine.finalise(it.id) } }.forEach { it.join() }
        reopen(unlock = true)
        record()
        val rows = outbox()
        val manifests = rows.map { manifestOf(it) }
        assertEquals(listOf(1L, 2L, 3L), manifests.map { it["seq"].asWhole() })
        val before = listOf("") + rows.take(2).map { signedHash(it.manifest) }
        assertEquals(before, manifests.map { it["prev"].asText() })
        direct()
        sync()
        assertEquals(3L, server.devices.values.single().seq)
        assertEquals(3, server.packages.stored.size)
    }

    @Test
    fun `is refused when something is missing, and the draft stays`() = atWork({
        listOf("form-1", "secret", "later").forEach { addForm(it) }
    }) {
        val made = draft()
        val secret = draft("secret")
        val later = draft("later")
        server.addForm("secret", """{"encryption":{"mode":"e2ee","recipients":["age1classic"]}}""")
        val recipient = server.identity.recipient
        server.addForm("later", """{"encryption":{"mode":"sealed-2","recipients":["$recipient"]}}""")
        sync()
        assertFails(Code.FILE_MISSING) { engine.finalise(made.id, listOf("gone.jpg")) }
        assertFails(Code.NOT_FOUND) { engine.finalise("unknown") }
        // An end-to-end form without keys must never be sealed to the server instead.
        assertFails(Code.FORM_NOT_READY) { engine.finalise(secret.id) }
        // Nor is a way of sealing guessed that only a later app knows.
        assertFails(Code.UPDATE_NEEDED) { engine.finalise(later.id) }
        // Nobody fills in a form for nothing.
        assertFails(Code.FORM_NOT_READY) { draft("secret") }
        assertFails(Code.UPDATE_NEEDED) { draft("later") }
        engine.finalise(made.id)
        assertFails(Code.NOT_A_DRAFT) { engine.finalise(made.id) }
        assertFails(Code.NOT_A_DRAFT) { vault.records.discard(made.id) }
        assertEquals(2, states().count { it == "draft" })
        val (sealed, known) = vault.db.read { tx ->
            Tables.sealed.files(tx).toSet() to Tables.outbox.all(tx).map { it.bytes }.toSet()
        }
        assertEquals(emptySet<String>(), sealed - known)
    }

    @Test
    fun `refuses answers that are larger than the server takes`() = atWork {
        val made = draft { "x".repeat(21 shl 20) }
        assertFails(Code.RECORD_TOO_LARGE) { engine.finalise(made.id) }
        assertEquals(listOf("draft"), states())
    }

    /** The contract: a new manifest for the same record keeps the time at which the record was finished. */
    @Test
    fun `says when the record was finished, also in a later manifest`() = atWork {
        server.packages.reject = { "too_large" }
        val finished = phone.now()
        val made = record()
        sync()
        pass(MINUTES)
        server.packages.reject = { null }
        engine.retry(made.id)
        sync()
        val times = server.packages.manifests().map { it["iat"].asWhole() }
        assertEquals(listOf(finished, finished), times)
        assertEquals(listOf("sent"), states())
    }
}
