// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.core.crypto.asText
import io.github.obhijatra.app.core.crypto.fingerprintOf
import io.github.obhijatra.app.core.crypto.text
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code.FORM_NOT_READY
import io.github.obhijatra.app.sync.device.DeviceError.Code.KEYS_NOT_ACCEPTED
import io.github.obhijatra.app.sync.device.DeviceError.Code.NOT_COMPARED
import io.github.obhijatra.app.sync.device.DeviceError.Code.UPDATE_NEEDED
import io.github.obhijatra.app.sync.device.sync.Cargo
import io.github.obhijatra.app.sync.device.sync.FormItem
import io.github.obhijatra.app.sync.device.sync.ItemKind
import io.github.obhijatra.app.sync.device.sync.Policy
import io.github.obhijatra.app.sync.device.sync.cargoOf
import io.github.obhijatra.app.sync.device.sync.readForm
import io.github.obhijatra.app.sync.device.unlessDamaged
import java.io.InputStream
import java.text.Collator
import kotlinx.serialization.builtins.serializer
import kotlinx.serialization.json.JsonObject

data class FormSummary(
    /** The form as the server describes it now. */
    val item: FormItem,
    /**
     * The newest version that is here in full, which is the one to fill in. Null while the first one is still
     * being downloaded.
     */
    val ready: String?,
    /** Bytes still to be downloaded for the current version. */
    val missing: Long,
    /** Among them is a large file, for which the form may have to wait until there is Wi-Fi. */
    val lacksLargeFile: Boolean,
    /** Who can open the records of this form that are finished now. */
    val sealing: Sealing,
    val question: KeyQuestion,
    /** What the server asks for, to be given to [Library.acceptSealing]; null if there is nothing to accept. */
    val sealingChange: Sealing?
) {
    /** The form's ID on the server. */
    val id: String get() = item.id
}

/** Who can open the records of a form, in words that people can compare. */
data class Sealing(
    /** "sealed": the server can. "e2ee": only the holders of the keys can. */
    val mode: String,
    /** The fingerprint of every key, as the key holder's page shows it. Empty when the server can. */
    val keys: List<String>
)

/** The mode and the keys to seal a record with. */
internal data class SealFor(val mode: String, val recipients: List<String>)

/** A file that some version of a form needs. */
internal data class NeededFile(val sha256: String, val size: Long, val type: String, val name: String)

/** What the server has sent: forms with their files, projects, messages; and settings made on this phone. */
class Library internal constructor(
    private val c: VaultContext,
    private val files: Files,
    private val rows: Rows,
    internal val trust: Trust,
    private val siteKeys: suspend () -> List<String>
) {
    private val openForms = OpenForms()

    // ---- Any object ----

    /** One that is damaged is left out; the server sends it again. */
    suspend fun <T : Any> all(kind: ItemKind<T>): List<T> = c.off {
        val rows = c.db.read { Tables.objects.all(it, kind.name) }
        val all = rows.mapNotNull { unlessDamaged { c.openItem(kind, it) } }
        if (all.size < rows.size) c.fetchAllAgain()
        all
    }

    suspend fun <T> one(kind: ItemKind<T>, id: String): T? = c.off {
        c.db.read { Tables.objects.get(it, kind.name, id) }?.let { c.pulled { c.openItem(kind, it) } }
    }

    /** What the administrator asks of this app. */
    suspend fun policy(): Policy = all(ItemKind.SITE).firstOrNull()?.policy ?: Policy()

    internal suspend fun prepare(kind: String, id: String, generation: Long, data: JsonObject): ObjectRow = c.off {
        ObjectRow(kind, id, generation, box = c.lockJson(OBJECTS, "$kind|$id", JsonObject.serializer(), data))
    }

    // ---- Messages ----

    /** IDs of messages the person has not opened yet. */
    suspend fun unread(): Set<String> = c.db.read { tx ->
        Tables.objects.all(tx, MESSAGE).filter { !it.read }.map { it.id }.toSet()
    }

    suspend fun markRead(message: String) {
        c.db.write { tx ->
            Tables.objects.get(tx, MESSAGE, message)?.let { Tables.objects.put(tx, it.copy(read = true)) }
        }
        c.changed(Topic.MESSAGES)
    }

    // ---- Settings made on this phone ----

    /**
     * A setting that a screen has stored, encrypted like the answers. Null also for one that is damaged: nothing
     * depends on a setting.
     */
    suspend fun setting(name: String): String? = c.off {
        val row = c.db.read { Tables.settings.get(it, name) }
        row?.let { unlessDamaged { c.openJson(SETTINGS, name, String.serializer(), it.box) } }
    }

    suspend fun setSetting(name: String, value: String) {
        val row = c.off { SettingRow(name, c.lockJson(SETTINGS, name, String.serializer(), value)) }
        c.db.write { Tables.settings.put(it, row) }
        c.changed(Topic.SETTINGS)
    }

    internal suspend fun dropSetting(name: String) {
        if (!c.db.read { Tables.settings.has(it, name) }) return
        c.db.write { Tables.settings.delete(it, name) }
        c.changed(Topic.SETTINGS)
    }

    // ---- Who can open records ----

    /**
     * The form that decides how a record is sealed now: the one it was filled with, the one that took its place
     * if the server has deleted it, or else the version it was filled with.
     */
    internal suspend fun formNow(form: String, version: String): FormItem? {
        one(ItemKind.FORM, form)?.let { return it }
        val filled = version(version) ?: return null
        // The form of this name in this project, whatever ID the server gives it now.
        return all(ItemKind.FORM).find { it.project == filled.project && it.xmlFormId == filled.xmlFormId } ?: filled
    }

    /**
     * How to seal a record of this form now. Throws KEYS_NOT_ACCEPTED as long as the person has not been asked,
     * and FORM_NOT_READY when the server names no key. [begun] is what the form was called when the record was begun.
     */
    internal suspend fun sealing(form: FormItem, begun: FormName? = null): SealFor {
        val (accepted, question) = trust.decide(form, begun)
        if (accepted != null) return SealFor(E2EE, accepted)
        if (question == KeyQuestion.NONE_LEFT) throw DeviceError(FORM_NOT_READY)
        if (question != KeyQuestion.NOTHING) throw DeviceError(KEYS_NOT_ACCEPTED)
        // A later version of the server may know more ways than this app does.
        if (form.encryption.mode != SEALED) throw DeviceError(UPDATE_NEEDED)
        return SealFor(SEALED, siteKeys())
    }

    /** Who will be able to open a record that is finished now; null if nothing is known of its form any more. */
    internal suspend fun sealingNow(form: String, version: String, begun: FormName?): Sealing? =
        formNow(form, version)?.let { describe(it, trust.decide(it, begun)) }

    /**
     * The person has compared the keys with their holder. Give back the change that was shown: if the server has
     * named yet other keys meanwhile, this throws NOT_COMPARED.
     */
    suspend fun acceptSealing(form: String, shown: Sealing) {
        val item = one(ItemKind.FORM, form) ?: throw DeviceError(NOT_COMPARED)
        if (summary(item, emptySet()).sealingChange != shown) throw DeviceError(NOT_COMPARED)
        trust.accept(item, if (shown.mode == E2EE) recipientsOf(item.encryption) else null)
        c.changed(Topic.FORMS)
    }

    // ---- Forms ----

    /** The forms this person may fill in now. */
    suspend fun forms(): List<FormSummary> = c.off {
        val have = completeFiles()
        all(ItemKind.FORM).map { summary(it, have) }.sortedWith(compareBy(Collator.getInstance()) { it.item.name })
    }

    suspend fun form(id: String): FormSummary? = c.off {
        one(ItemKind.FORM, id)?.let { summary(it, completeFiles()) }
    }

    /** The form to begin a record with; null if it is not here. Nothing takes its version away before it is held. */
    suspend fun begin(id: String): FormToFill? = alone {
        form(id)?.let { form -> FormToFill(form, form.ready?.let { openForms.open(it, form.item.formName) }) }
    }

    /** Keeps a version here, and the sent record that was filled with it, until it is closed. */
    internal suspend fun hold(version: String, record: String): OpenForm = alone {
        openForms.open(version, record = record)
    }

    internal fun isHeld(version: String): Boolean = openForms.isOpen(version)

    internal fun isBeingCorrected(record: String): Boolean = openForms.isBeingCorrected(record)

    /** What a record needs to be opened again: the version it was filled with, under the ID its form had. */
    suspend fun version(id: String): FormItem? = c.off { c.db.read { Tables.versions.get(it, id) }?.let(::openVersion) }

    /** The XForm of a version. Throws FORM_NOT_READY until it has been downloaded. */
    suspend fun xform(version: String): String = c.off {
        val item = version(version) ?: throw DeviceError(FORM_NOT_READY)
        text(stored(item.xform.sha256).use { it.readBytes() })
    }

    /**
     * An attachment of a form by its name (whatever its case): a stored file, or a list written as CSV from the
     * rows on this phone. Null if the form has no such attachment. Reading the stream blocks.
     */
    suspend fun attachment(version: String, name: String): InputStream? = c.off {
        val found = version(version)?.attachments?.find { it.name.lowercase() == name.lowercase() }
        when {
            found == null -> null

            // Without the list, as after the person lost the form, a draft can still be finished.
            found.list != null ->
                rows.csv(found.list, one(ItemKind.LIST, found.list)?.properties.orEmpty())

            else -> stored(found.file?.sha256.orEmpty())
        }
    }

    private suspend fun stored(sha256: String): InputStream {
        val row = files.row(files.idFor(sha256))
        if (row?.complete != true) throw DeviceError(FORM_NOT_READY)
        return files.content(row).stream()
    }

    internal suspend fun prepareVersion(form: String, data: JsonObject, order: Long): VersionRow = c.off {
        val id = data["version_id"].asText().orEmpty()
        VersionRow(id, form, order, c.lockJson(VERSIONS, id, JsonObject.serializer(), data))
    }

    /** Files that forms need and that are not here yet, small ones first. */
    internal suspend fun missingFiles(): List<NeededFile> = c.off {
        val have = completeFiles()
        all(ItemKind.FORM).flatMap(::neededFiles).distinctBy { it.sha256 }
            .filter { files.idFor(it.sha256) !in have }.sortedBy { it.size }
    }

    /**
     * Deletes versions that nobody needs any more, and then files that no version needs. Needed are the newest
     * version of each form, the one before it until the newest is here in full, every version that a record on this
     * phone was filled with, and those that are open. With a form go the answers that its next record would have
     * begun with.
     */
    internal suspend fun tidy() = alone {
        c.off {
            val forms = forms()
            val keep = forms.flatMap { listOf(it.item.versionId, it.ready) }.toSet()
            // Some form is damaged, and comes again. Until then nobody knows what it needs.
            if (c.db.read { Meta.pull.get(it) }?.open == true) return@off
            val kept = c.db.write { tx ->
                val (needed, old) = Tables.versions.all(tx).partition {
                    it.id in keep || isHeld(it.id) || Tables.records.countBy(tx, "version", it.id) > 0
                }
                old.forEach { Tables.versions.delete(tx, it.id) }
                LastAnswers.forgetOthers(tx, forms.mapTo(HashSet()) { it.id })
                needed
            }
            // Of a damaged version nobody knows which files it needs, so then all of them stay.
            val versions = kept.map { unlessDamaged { openVersion(it) } ?: return@off }
            val needed = versions.flatMap(::neededFiles).map { files.idFor(it.sha256) }.toSet()
            files.remove(c.db.read { Tables.files.by(it, "owner", LIBRARY) }.map { it.id }.filter { it !in needed })
        }
    }

    /** While this runs, no form version comes or goes because of a record. */
    internal suspend fun <T> alone(work: suspend () -> T): T = c.alone("library", work)

    /**
     * Takes over the version of a form that a record from another store was filled with, unless it is here.
     * [order] places it among the versions here: an old one must not count as the newest.
     */
    internal suspend fun takeVersion(from: Library, id: String, order: (theirs: Long) -> Long) = c.off {
        val row = from.c.db.read { Tables.versions.get(it, id) } ?: return@off
        val data = from.c.openJson(VERSIONS, row.id, JsonObject.serializer(), row.box)
        val fresh = prepareVersion(row.form, data, order(row.order))
        c.db.write { tx -> if (!Tables.versions.has(tx, id)) Tables.versions.put(tx, fresh) }
        for (needed in neededFiles(readForm(row.form, data))) {
            val theirs = from.files.get(from.files.idFor(needed.sha256))
            val here = files.idFor(needed.sha256)
            if (theirs?.complete == true && files.row(here)?.complete != true) {
                files.take(from.files, theirs, here, LIBRARY)
            }
        }
    }

    private suspend fun summary(item: FormItem, have: Set<String>): FormSummary = c.off {
        val decision = trust.decide(item)
        val asked = describe(item.encryption.mode, recipientsOf(item.encryption))
        val missing = neededFiles(item).filter { files.idFor(it.sha256) !in have }
        FormSummary(
            item = item,
            ready = newestReady(item, have),
            missing = missing.sumOf { it.size },
            lacksLargeFile = missing.any { cargoOf(it.size) == Cargo.LARGE_FILE },
            sealing = describe(item, decision),
            question = decision.question,
            sealingChange = asked.takeIf {
                decision.question in setOf(KeyQuestion.FIRST, KeyQuestion.KEYS, KeyQuestion.OPENED)
            }
        )
    }

    private suspend fun newestReady(item: FormItem, have: Set<String>): String? {
        for (row in c.db.read { Tables.versions.by(it, "form", item.id) }.sortedByDescending { it.order }) {
            val version = unlessDamaged { openVersion(row) }
            // Only the newest one can come again.
            if (version == null && row.id == item.versionId) c.fetchAllAgain()
            if (version != null && isReady(version, have)) return row.id
        }
        return null
    }

    private suspend fun isReady(item: FormItem, have: Set<String>): Boolean {
        if (neededFiles(item).any { files.idFor(it.sha256) !in have }) return false
        val lists = item.attachments.mapNotNull { it.list }
        // On a new phone rows arrive over many pages. Until the first complete state is here a list may lack rows,
        // and a person would think that they do not exist.
        return lists.isEmpty() || c.db.read { tx ->
            Meta.pull.get(tx)?.whole == true && lists.all { Tables.objects.has(tx, LIST, it) }
        }
    }

    private suspend fun completeFiles(): Set<String> =
        c.db.read { Tables.files.by(it, "owner", LIBRARY) }.filter { it.complete }.map { it.id }.toSet()

    private fun openVersion(row: VersionRow): FormItem =
        readForm(row.form, c.openJson(VERSIONS, row.id, JsonObject.serializer(), row.box))

    private companion object {
        const val SETTINGS = "settings"
        const val VERSIONS = "versions"
        val MESSAGE = ItemKind.MESSAGE.name
        val LIST = ItemKind.LIST.name
    }
}

private const val OBJECTS = "objects"

internal fun <T> VaultContext.openItem(kind: ItemKind<T>, row: ObjectRow): T =
    kind.read(row.id, openJson(OBJECTS, "${row.kind}|${row.id}", JsonObject.serializer(), row.box))

private fun describe(mode: String, keys: List<String>) = Sealing(mode, keys.map(::fingerprintOf))

private fun describe(form: FormItem, decision: Decision): Sealing =
    decision.accepted?.let { describe(E2EE, it) } ?: describe(form.encryption.mode, recipientsOf(form.encryption))

private fun neededFiles(item: FormItem): List<NeededFile> =
    listOf(NeededFile(item.xform.sha256, item.xform.size, "application/xml", "form.xml")) +
        item.attachments.mapNotNull { a -> a.file?.let { NeededFile(it.sha256, it.size, a.type, a.name) } }
