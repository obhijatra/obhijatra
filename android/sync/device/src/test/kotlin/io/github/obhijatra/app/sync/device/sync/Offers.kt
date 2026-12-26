// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.sync.device.vault.json
import io.github.obhijatra.app.sync.device.vault.with
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject

// What made-up servers offer in tests besides forms.

/** A form with the rows of a list as an attachment. */
internal const val LIST_FORM = """{"attachments":[{"name":"people.csv","list":"list-1"}]}"""

/** The row's ID in forms; the server calls it by another one between itself and a phone. */
internal fun uuidOf(n: Int) = "00000000-0000-4000-8000-${"$n".padStart(12, '0')}"

internal fun MadeUpServer.addList(id: String = "list-1") {
    val list = """{"project":"project-1","name":"people","title":"People","properties":["age","village"]}"""
    put("list", id, json(list))
}

internal fun MadeUpServer.addRow(n: Int, change: String = "{}", list: String = "list-1") {
    val row = """{"list":"$list","uuid":"${uuidOf(n)}","label":"Person $n","version":1,"owner":"",
        "data":{"age":"30","village":"Test"}}"""
    put("entity", "row-$n", json(row).with(change))
}

internal fun MadeUpServer.addMessage(id: String, title: String, body: String = "", at: Int = 1) =
    put("message", id, json("""{"title":"$title","body":"$body","from":"Office","at":$at}"""))

/** What a form says about a file to download. */
internal fun attachment(name: String, type: String, file: JsonObject): String =
    json("""{"name":"$name","type":"$type"}""").let { JsonObject(it + file) }.toString()

internal val JsonObject.sha256: String get() = this["sha256"].asText().orEmpty()

/** What all phones have reported about the orders they got, for example "c-1 done". */
internal val MadeUpServer.results: List<String>
    get() = devices.values.flatMap { it.checkIns }.flatMap { it.getValue("commands").jsonArray }
        .map { it.jsonObject }.map { "${it["id"].asText()} ${it["result"].asText()}" }
