// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.core.crypto.text
import io.github.obhijatra.app.sync.device.Earlier
import io.github.obhijatra.app.sync.device.phone.TestIdentity
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.contentOf
import kotlinx.serialization.json.JsonObject
import org.junit.Assert.assertEquals

// What tests about joining a server once more have in common.

/** Adds a form that only the holder of the office's key can read, end to end. */
internal fun MadeUpServer.addSecretForm() {
    addForm("secret", """{"encryption":{"mode":"e2ee","recipients":["${identity.recipient}"]}}""")
}

internal suspend fun Field.earlier(): List<Earlier> = device.earlier(person)

/** The person gives the old PIN and says that the store is theirs. */
internal suspend fun Field.bringOver(old: String) {
    device.openEarlier(old, GOOD_PIN)
    device.bringOver(old, person)
    quiet()
}

/** The account that joined first. */
internal val Field.account: String get() = server.devices.values.first().account

/** The phone's device IDs on the server, in the order in which it joined. */
internal val Field.devices: List<String> get() = server.devices.values.map { it.id }

/** Only the store of the person who joined last is left, and only their keys. */
internal suspend fun Field.assertOnlyMine(message: String = "") {
    reopen(unlock = true)
    assertEquals(message, listOf(person), device.people.value.map { it.id })
    assertEquals(message, 2, phone.databases.names().size)
    assertEquals(message, 4, phone.keys.names().size)
}

/** The contents of a record's files as text, on the phone. */
internal suspend fun Field.textsOf(made: Made): List<String> =
    vault.files.list(made.id).map { text(vault.contentOf(it.id)) }

/** The same as the server has them. */
internal fun Field.received(made: Made): List<String>? =
    server.packages.records[made.instance]?.files?.map { text(it.bytes) }

/** The device that handed in a record. */
internal fun Field.senderOf(made: Made): String? = server.packages.records[made.instance]?.device

internal val JsonObject.instance: String get() = this["instance"].asText().orEmpty()

/** True if the holder of this key can read a package that has arrived. */
internal fun MadeUpServer.canOpen(id: String, holder: TestIdentity): Boolean = try {
    packages.openFor(id, holder).instance.isNotEmpty()
} catch (_: Exception) {
    false
}
