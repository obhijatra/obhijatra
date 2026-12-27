// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.core.crypto.parseStrictObject
import io.github.obhijatra.app.core.crypto.sha256
import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.core.crypto.uuid
import java.io.InputStream
import kotlinx.serialization.json.JsonObject

// Forms, answers and files that nobody has ever filled in.

/** What describes a form of which nothing else is said. */
const val DEFINITION = "<h:html>made up</h:html>"

/** A form as the server describes it. What stands in [change] takes the place of its fields. */
fun formData(change: String = "{}"): JsonObject = json(
    """{"project":"project-1","xml_form_id":"household","name":"Household visit","titles":{},
        "version_id":"version-1","version":"1","state":"open",
        "xform":{"sha256":"${sha256(DEFINITION)}","size":${DEFINITION.length}},
        "attachments":[],"encryption":{"mode":"sealed"},
        "settings":{"auto_send":true,"keep_sent_days":30,"allow_edit_sent":false}}"""
).with(change)

/** The settings of a form whose records the person may correct. */
const val MAY_EDIT = """{"settings":{"auto_send":true,"keep_sent_days":30,"allow_edit_sent":true}}"""

val listData: JsonObject =
    json("""{"project":"project-1","name":"people","title":"People","properties":["age","village"]}""")

fun json(text: String): JsonObject = parseStrictObject(text)

/** This object with the fields of another one in place of its own. */
fun JsonObject.with(change: String) = JsonObject(this + json(change))

/** Stores an object as a pull does. */
suspend fun Vault.putObject(kind: String, id: String, data: JsonObject) {
    val row = library.prepare(kind, id, 1, data)
    db.write { Tables.objects.put(it, row) }
}

/** Stores a form as a pull does. */
suspend fun Vault.addForm(id: String = "form-1", data: JsonObject = formData()) {
    val order = db.read { Tables.versions.count(it) } + 1
    val version = library.prepareVersion(id, data, order)
    putObject("form", id, data)
    db.write { Tables.versions.put(it, version) }
}

/** Stores a form with the file that describes it, as a pull and a download do. */
suspend fun Vault.addForm(id: String, xform: String, change: String = "{}") {
    val sha256 = addLibraryFile(xform.utf8())
    val file = """{"xform":{"sha256":"$sha256","size":${xform.utf8().size}},"version_id":"$id-v1"}"""
    addForm(id, formData(file).with(change))
}

/** Stores a file that forms need, as a download does, and returns its hash. */
suspend fun Vault.addLibraryFile(content: ByteArray): String {
    val sha256 = sha256(content)
    val id = files.idFor(sha256)
    files.begin(id, LIBRARY, Label("form.xml", "application/xml"), content.size.toLong())
    files.append(id, content)
    check(files.accept(id, sha256))
    return sha256
}

/** Begins a record and returns its ID. */
suspend fun Vault.newDraft(
    form: String = "form-1",
    version: String = "version-1",
    xml: String = "<data><name>Rahima</name></data>",
    title: String = "Rahima",
    place: String? = null,
    corrects: String? = null,
    instance: String = "uuid:${uuid()}"
): String = records.create(NewDraft(form, version, instance, Answers(xml, title, place), corrects))

suspend fun Vault.addFile(record: String, name: String, content: ByteArray, type: String = "image/jpeg") =
    files.add(record, name, type, content.inputStream(), content.size.toLong())

suspend fun Vault.contentOf(file: String): ByteArray = files.content(file).stream().use { it.readBytes() }

/** Makes something unreadable in every row that is chosen, as a worn-out disk does. There has to be one. */
suspend fun Vault.spoil(table: String, where: String = "1", column: String = "box") {
    db.spoil(table, where, column)
    // Otherwise it would come to light only when the app is opened again.
    trim()
}

internal suspend fun Store.spoil(table: String, where: String, column: String) = write { tx ->
    check(tx.execute("UPDATE $table SET $column = zeroblob(length($column)) WHERE $where") > 0)
}

/** Bytes of any number that are different everywhere. */
fun madeUp(size: Int) = ByteArray(size) { (it * 31 + (it shr 8) * 7 + (it shr 16) * 13).toByte() }

/** The same without holding them. */
fun madeUpStream(size: Long): InputStream = object : InputStream() {
    private var at = 0L

    override fun read(): Int = if (at == size) -1 else byteAt(at++).toInt() and 0xff

    override fun read(into: ByteArray, offset: Int, length: Int): Int {
        if (at == size) return if (length == 0) 0 else -1
        val n = minOf(size - at, length.toLong()).toInt()
        for (i in 0 until n) into[offset + i] = byteAt(at + i)
        at += n
        return n
    }

    private fun byteAt(i: Long) = (i * 31 + (i shr 8) * 7 + (i shr 16) * 13).toByte()
}
