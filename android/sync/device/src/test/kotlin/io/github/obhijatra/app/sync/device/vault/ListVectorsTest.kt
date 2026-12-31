// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.core.crypto.asWhole
import io.github.obhijatra.app.sync.device.obj
import io.github.obhijatra.app.sync.device.objects
import io.github.obhijatra.app.sync.device.str
import io.github.obhijatra.app.sync.device.sync.EntityChange
import io.github.obhijatra.app.sync.device.sync.newTreeForm
import io.github.obhijatra.app.sync.device.sync.readEntities
import io.github.obhijatra.app.sync.device.sync.visitForm
import io.github.obhijatra.app.sync.device.vectors
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonPrimitive
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * contracts/vectors/lists.json says what a form sees of a shared list after records that were made without
 * internet, and what those records ask of the list. The tests of the server and of the web app read the same file.
 */
class ListVectorsTest {
    private val forms = mapOf("entity-new.xml" to newTreeForm, "entity-change.xml" to visitForm)
    private val branch = Regex(",([0-9a-f-]{36})(?=,)")

    @Test
    fun `every form sees what the records before it made of a list`() {
        val vectors = vectors("lists.json")
        val cases = vectors.objects("cases")
        assertTrue("only ${cases.size} cases", cases.size >= 8)
        for (case in cases) {
            onPhone {
                begin(vectors.getValue("properties"), case.objects("rows"))
                val branches = finishAll(case.objects("records"))
                val seen = table().replace(branch) { found ->
                    val own = found.groupValues[1]
                    "," + (branches.entries.find { it.value == own }?.key ?: "*")
                }
                val expected = (case.getValue("file") as JsonArray).joinToString("") { it.asText() + "\r\n" }
                assertEquals(case.str("name"), expected, seen)
            }
        }
    }

    private suspend fun Place.begin(properties: Any, rows: List<JsonObject>) {
        for ((name, form) in forms) {
            vault.addForm(name, form, """{"attachments":[{"name":"trees.csv","list":"list-1"}]}""")
        }
        val list = """{"project":"project-1","name":"trees","title":"Trees","properties":$properties}"""
        val pulled = rows.map {
            val uuid = it.str("uuid")
            val version = checkNotNull(it["version"].asWhole())
            PulledRow("id-of-$uuid", uuid, it.str("label"), version, texts(it.obj("data")))
        }
        vault.pull(Pulled(mapOf("list-1" to pulled), objects = listOf(Triple("list", "list-1", list))), whole = true)
    }

    /**
     * Finishes the records one after the other. The phone makes up the branch of a row, so each record gets that
     * one in place of the one in the vector. Returns the phone's branches by the vector's.
     */
    private suspend fun Place.finishAll(records: List<JsonObject>): Map<String, String> {
        val branches = HashMap<String, String>()
        for (record in records) {
            val form = record.str("form")
            val xml = record.str("xml")
            val change = changeIn(record.obj("change"))
            val asked = readEntities(forms.getValue(form), xml).map { it.copy(trunk = it.trunk ?: 0) }
            assertEquals(listOf(change), asked)
            if (change.branch.isNotEmpty() && change.branch !in branches) {
                val shown = table().split("\r\n").first { it.startsWith(change.row) }
                branches[change.branch] = checkNotNull(branch.find(shown, change.row.length)).groupValues[1]
            }
            val own = branches[change.branch]
            vault.finish(vault.newDraft(form, "$form-v1", if (own == null) xml else xml.replace(change.branch, own)))
        }
        return branches
    }

    private suspend fun Place.table(): String =
        checkNotNull(vault.library.attachment("entity-change.xml-v1", "trees.csv")).use { it.readBytes() }
            .decodeToString()

    private fun changeIn(change: JsonObject) = EntityChange(
        list = "trees",
        row = change.str("row"),
        create = change.getValue("create").jsonPrimitive.content.toBooleanStrict(),
        update = change.getValue("update").jsonPrimitive.content.toBooleanStrict(),
        label = change.str("label"),
        values = texts(change.obj("values")),
        base = checkNotNull(change["base"].asWhole()),
        trunk = change["trunk"].asWhole(),
        branch = change.str("branch")
    )

    private fun texts(values: JsonObject) = values.mapValues { (_, value) -> checkNotNull(value.asText()) }
}
