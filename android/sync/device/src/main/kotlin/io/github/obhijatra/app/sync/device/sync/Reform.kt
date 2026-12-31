// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code.KEYS_UNAVAILABLE
import io.github.obhijatra.app.sync.device.DeviceError.Code.NOT_FOUND
import io.github.obhijatra.app.sync.device.each
import io.github.obhijatra.app.sync.device.isCode
import io.github.obhijatra.app.sync.device.unlessDamaged
import io.github.obhijatra.app.sync.device.vault.FormVersion
import io.github.obhijatra.app.sync.device.vault.PackageRow
import io.github.obhijatra.app.sync.device.vault.Tables
import io.github.obhijatra.app.sync.device.vault.Topic
import io.github.obhijatra.app.sync.device.vault.Vault

// A server that was set up again from a backup may not know a form that this phone has records of, or that the person
// may fill it in. It refuses them, and they are kept. When the form comes back, it has another ID; its project, name
// and version tell that it is the same (contracts/osp-v1.md, section 2).

/** A form as which a record can be sent that the server does not know. */
data class FormChoice(
    /** The form's ID. */
    val form: String,
    val name: String,
    val version: String,
    val project: String,
    /** The name of the project; "" if it is not known. */
    val projectName: String
)

/** Sends records again whose form or right has come back in the same project. Called at the end of a pull. */
internal suspend fun reform(vault: Vault) {
    val packages = lost(vault)
    if (packages.isEmpty()) return
    val forms = vault.library.all(ItemKind.FORM)
    val projects = vault.library.all(ItemKind.PROJECT).map { it.id }.toSet()
    try {
        // One that cannot be read any more, or for which there is no room, does not keep the others here.
        each(packages) { p ->
            val wanted = unlessDamaged { vault.registry.openForm(p.about) } ?: return@each
            val form = forms.find { it.project == wanted.project && isSame(it, wanted) }
            if (p.reason == NOT_ALLOWED) {
                comeBack(vault, p, form, isOpen = wanted.project in projects)
            } else if (form != null && p.triedVersion != form.versionId) {
                // Once for each version: the server may have a reason that this phone does not know.
                sendAsForm(vault, p, form)
            }
        }?.let { throw it }
    } catch (e: DeviceError) {
        // Behind a locked screen the phone may not give out the key for the names of forms. The next pull tries again.
        if (!e.isCode(KEYS_UNAVAILABLE)) throw e
    }
}

/**
 * One that was refused because the person had no role in the project. It goes once when the project is there, and again
 * only after the project was away: the server may have a reason that this phone does not know.
 */
private suspend fun comeBack(vault: Vault, p: PackageRow, form: FormItem?, isOpen: Boolean) {
    if (!isOpen && p.triedVersion.isNotEmpty()) {
        vault.db.write { tx -> Tables.outbox.get(tx, p.id)?.let { Tables.outbox.put(tx, it.copy(triedVersion = "")) } }
    }
    if (!isOpen || p.triedVersion.isNotEmpty()) return
    if (form != null) return sendAsForm(vault, p, form)
    packAnew(vault, p) { it.copy(triedVersion = it.version) }
    vault.changed(Topic.RECORDS, Topic.OUTBOX)
}

/** The forms of this name and version in every project, for a record whose form the server does not know. */
internal suspend fun formChoices(vault: Vault, record: String): List<FormChoice> {
    val p = unknown(vault, record) ?: return emptyList()
    val wanted = vault.registry.openForm(p.about)
    val projects = vault.library.all(ItemKind.PROJECT).associate { it.id to it.name }
    return vault.library.all(ItemKind.FORM).filter { isSame(it, wanted) }
        .map { FormChoice(it.id, it.name, it.version, it.project, projects[it.project].orEmpty()) }
}

/** Sends a record as one of its choices. */
internal suspend fun sendAs(vault: Vault, record: String, form: String) {
    val isChoice = formChoices(vault, record).any { it.form == form }
    val p = unknown(vault, record)
    val item = vault.library.one(ItemKind.FORM, form)
    if (p == null || item == null || !isChoice) throw DeviceError(NOT_FOUND)
    sendAsForm(vault, p, item)
}

private fun isSame(form: FormItem, wanted: FormVersion) =
    form.xmlFormId == wanted.xmlFormId && form.version == wanted.version

private suspend fun lost(vault: Vault): List<PackageRow> =
    vault.packages(vault.ledger().packages.values.filter { it.isLost })

private suspend fun unknown(vault: Vault, record: String): PackageRow? =
    vault.packages(vault.ledger().packages.of(record).filter { it.isLost && it.reason == UNKNOWN_FORM }).firstOrNull()

private suspend fun sendAsForm(vault: Vault, p: PackageRow, form: FormItem) {
    val about = vault.registry.lockForm(form)
    packAnew(vault, p) {
        it.copy(form = form.id, version = form.versionId, about = about, triedVersion = form.versionId)
    }
    vault.changed(Topic.RECORDS, Topic.OUTBOX)
}
