// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.Digest
import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.core.crypto.isRecipient
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive

/**
 * A kind of object that the store keeps as the server sent it, and how to read it. Reading never fails: what
 * this app cannot do without was checked when the page came ([fits]), and the rest has a value for "not
 * there". So a server that leaves something out does not make a list of forms unreadable.
 */
class ItemKind<T> private constructor(val name: String, internal val read: (id: String, data: JsonObject) -> T) {
    companion object {
        val SITE = ItemKind("site", ::readSite)
        val ACCOUNT = ItemKind("account", ::readAccount)
        val PROJECT = ItemKind("project", ::readProject)
        val FORM = ItemKind("form", ::readForm)
        val LIST = ItemKind("list", ::readList)
        val SUBMISSION = ItemKind("submission", ::readSubmission)
        val MESSAGE = ItemKind("message", ::readMessage)
    }
}

private fun readSite(id: String, d: JsonObject) = SiteItem(
    id = id,
    name = d.str("name"),
    languages = d["languages"].asTexts().orEmpty(),
    policy = readPolicy(d["policy"]),
    descriptor = d.str("descriptor")
)

private fun readAccount(id: String, d: JsonObject) = AccountItem(
    id = id,
    name = d.str("name"),
    capabilities = d["capabilities"].asTexts().orEmpty(),
    properties = textValues(d["properties"])
)

private fun readProject(id: String, d: JsonObject) = ProjectItem(
    id = id,
    name = d.str("name"),
    description = d.str("description"),
    colour = d.str("colour"),
    capabilities = d["capabilities"].asTexts().orEmpty()
)

internal fun readForm(id: String, d: JsonObject) = FormItem(
    id = id,
    project = d.str("project"),
    xmlFormId = d.str("xml_form_id"),
    name = d.str("name"),
    titles = textValues(d["titles"]),
    versionId = d.str("version_id"),
    version = d.str("version"),
    state = d.str("state"),
    xform = readDigest(d["xform"]) ?: Digest("", 0),
    attachments = (d["attachments"] as? JsonArray).orEmpty().mapNotNull(::readAttachment),
    encryption = readEncryption(d["encryption"] as? JsonObject ?: noData),
    settings = (d["settings"] as? JsonObject ?: noData).let {
        FormSettings(
            // Only a clear "no" keeps finished records from going.
            autoSend = it["auto_send"] != JsonPrimitive(false),
            keepSentDays = it["keep_sent_days"].asSize()?.toDays() ?: 0,
            allowEditSent = it["allow_edit_sent"].isTrue()
        )
    }
)

private fun readAttachment(v: JsonElement): FormAttachment? {
    val a = v as? JsonObject ?: return null
    val name = a["name"].asText() ?: return null
    val list = a["list"].asText()
    return FormAttachment(name, a.str("type"), if (list == null) readDigest(a) else null, list)
}

/** What is not a key is passed over. */
private fun readEncryption(e: JsonObject) = Encryption(
    mode = e.str("mode"),
    recipients = (e["recipients"] as? JsonArray).orEmpty().mapNotNull { it.asText()?.takeIf(::isRecipient) }
)

private fun readList(id: String, d: JsonObject) = ListItem(
    id = id,
    project = d.str("project"),
    name = d.str("name"),
    title = d.str("title"),
    properties = d["properties"].asTexts().orEmpty()
)

private fun readSubmission(id: String, d: JsonObject) = SubmissionItem(
    id = id,
    instance = d.str("instance"),
    form = d.str("form"),
    state = d.str("state"),
    note = d.str("note"),
    revision = d["revision"].asSize() ?: 0,
    mayEdit = d["may_edit"].isTrue(),
    lists = d.str("lists")
)

private fun readMessage(id: String, d: JsonObject) = MessageItem(
    id = id,
    title = d.str("title"),
    body = d.str("body"),
    from = d.str("from"),
    at = d["at"].asSize() ?: 0
)

fun readCommand(d: JsonObject) = CommandItem(d.str("type"), d["since"].asSize() ?: 0, d.str("records"))

/** Checks the fields that this app relies on. Kinds that a later version of the contract adds are let through. */
internal fun fits(kind: String, d: JsonObject): Boolean = when (kind) {
    "site" -> d.hasText("descriptor") && d["policy"] is JsonObject

    "form" -> isForm(d)

    "list" -> d.hasText("name") && d["properties"].asTexts() != null

    "entity" -> !d.str("list").isEmpty() && !d.str("uuid").isEmpty() && d.hasText("label") &&
        d["version"].asSize() != null && d["data"] is JsonObject

    "command" -> d.hasText("type") && (d["since"] == null || d["since"].asSize() != null)

    "submission" -> d.hasText("instance") && d.hasText("state") && d.hasText("note")

    else -> true
}

private fun isForm(d: JsonObject): Boolean {
    if (d.str("version_id").isEmpty()) return false
    if (!listOf("name", "state", "project", "xml_form_id", "version").all(d::hasText)) return false
    if (readDigest(d["xform"]) == null || (d["encryption"] as? JsonObject)?.hasText("mode") != true) return false
    if ((d["settings"] as? JsonObject)?.get("keep_sent_days").asSize() == null) return false
    return (d["attachments"] as? JsonArray)?.all(::isAttachment) == true
}

private fun isAttachment(v: JsonElement) = readAttachment(v)?.let { it.list != null || it.file != null } == true

private fun JsonObject.str(name: String): String = this[name].asText().orEmpty()

private fun JsonObject.hasText(name: String): Boolean = this[name].asText() != null

/** Names and values, where a number or a yes becomes text. */
internal fun textValues(v: JsonElement?): Map<String, String> = (v as? JsonObject).orEmpty().mapValues { (_, value) ->
    when (value) {
        is JsonNull -> ""
        is JsonPrimitive -> value.content
        else -> value.toString()
    }
}
