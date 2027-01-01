// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.ContentFile
import io.github.obhijatra.app.core.crypto.Digest
import io.github.obhijatra.app.core.crypto.Kind
import io.github.obhijatra.app.core.crypto.digestOf
import io.github.obhijatra.app.core.crypto.readContent
import io.github.obhijatra.app.core.crypto.seal
import io.github.obhijatra.app.core.crypto.sign
import io.github.obhijatra.app.core.crypto.signedHash
import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.core.crypto.uuid
import io.github.obhijatra.app.core.crypto.writeContent
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.unlessDamaged
import io.github.obhijatra.app.sync.device.vault.Answers
import io.github.obhijatra.app.sync.device.vault.ChainState
import io.github.obhijatra.app.sync.device.vault.Change
import io.github.obhijatra.app.sync.device.vault.ChangeRow
import io.github.obhijatra.app.sync.device.vault.Outbox
import io.github.obhijatra.app.sync.device.vault.PackageRow
import io.github.obhijatra.app.sync.device.vault.PackageState
import io.github.obhijatra.app.sync.device.vault.Packed
import io.github.obhijatra.app.sync.device.vault.Part
import io.github.obhijatra.app.sync.device.vault.RecordRow
import io.github.obhijatra.app.sync.device.vault.RecordState
import io.github.obhijatra.app.sync.device.vault.SEALED
import io.github.obhijatra.app.sync.device.vault.StoredFile
import io.github.obhijatra.app.sync.device.vault.Tables
import io.github.obhijatra.app.sync.device.vault.Topic
import io.github.obhijatra.app.sync.device.vault.Vault
import java.io.FilterInputStream
import java.io.InputStream
import java.util.TimeZone
import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put

/** Limits of contracts/osp-v1.md, section 8. */
private const val MOST_CONTENT = 20L shl 20

/** Goes into the sealed content, so that the office can see where a record comes from. */
internal data class ClientInfo(val version: String, val os: String, val language: String)

/** Told the bytes sealed so far and in all. */
internal typealias OnProgress = (done: Long, total: Long) -> Unit

/** What a person can ask for when a record is finished. */
internal class PackOptions(
    val client: ClientInfo,
    /** Names of the files the record refers to. Left out: every file of the record. */
    val files: Collection<String>? = null,
    /** The finished answers of a draft. Until they are sealed it stays as it is. Left out: what is stored. */
    val answers: Answers? = null,
    val onProgress: OnProgress = { _, _ -> }
)

/**
 * Finishes a draft: seals its files and content, signs the manifest and puts the package in the outbox. In the same
 * transaction the draft becomes a finished record with exactly the answers and the files that were sealed, so there
 * is no moment at which a record is neither. Whatever breaks this off before leaves the draft as it was.
 */
internal suspend fun finalise(vault: Vault, record: String, o: PackOptions) =
    vault.off { Packing(vault, record, setOf(RecordState.DRAFT), o).run() }

/**
 * Seals a finished record again, from the copy on this phone, and puts it in the outbox. Used after a refusal, and
 * when the server asks for a record again. The server recognises a record that it already has.
 */
internal suspend fun packAgain(vault: Vault, record: String, o: PackOptions) =
    vault.off { Packing(vault, record, setOf(RecordState.FINAL, RecordState.SENT), o).run() }

/** Makes one record into a package. */
private class Packing(
    private val vault: Vault,
    private val record: String,
    private val from: Set<RecordState>,
    private val o: PackOptions
) {
    /** Names the package, and its sealed bytes. */
    private val id = uuid()
    private var done = 0L
    private var total = 0L

    suspend fun run() {
        val (stored, summary) = vault.records.open(record)
        val answers = o.answers ?: stored
        val row = vault.records.row(record)?.takeIf { it.state in from }?.namedBy(answers.xml)
            ?: throw DeviceError(Code.NOT_A_DRAFT)
        val head = vault.records.head(row)
        val form = vault.records.formOf(record)
        // Keys and settings are those of the form as it is now. The version of the record may have come with others.
        val formNow = vault.library.formNow(row.form, row.version) ?: throw DeviceError(Code.FORM_NOT_READY)
        val (mode, recipients) = vault.library.sealing(formNow, begun = head.form)
        if (answers.xml.length > MOST_CONTENT) throw DeviceError(Code.RECORD_TOO_LARGE)
        val files = files()
        // Files that the server has with the record this one corrects need not go again.
        val first = row.state == RecordState.DRAFT
        val known = if (first && mode == SEALED) arrived(row.group, summary.replaces) else null
        val (rows, changes) = changesOf(row, head.rows, form, answers.xml)
        total = files.sumOf { it.size }
        vault.ensureRoomForNotes(files.filter { known == null || it.from != known }.sumOf { it.size })
        val about = vault.registry.lockForm(form)
        val box = vault.records.lockHead(record, head.copy(title = answers.title, rows = rows))
        val body = o.answers?.let { vault.records.lockBody(record, it) }
        try {
            vault.writing.write {
                val parts = seal(answers.xml, files, known, recipients)
                val new = PackageRow(
                    id = id,
                    device = "",
                    seq = 0,
                    record = record,
                    instance = row.instance,
                    replaces = summary.replaces,
                    form = row.form,
                    version = row.version,
                    mode = mode,
                    manifest = "",
                    hash = "",
                    bytes = id,
                    parts = parts,
                    // One that was finished before goes once more because somebody asked for it.
                    auto = !first || formNow.settings.autoSend,
                    createdAt = if (row.finalAt > 0) row.finalAt else vault.phone.now(),
                    about = about
                )
                // Settings that come after a record was finished do not count for it.
                val keepDays = if (first) formNow.settings.keepSentDays else row.keepDays
                val kept = files.map { it.id }.toSet()
                vault.alone(CHAIN) {
                    val p = link(vault, new)
                    val own = vault.changes.prepare(ChangeRow(record, 0, p.row.seq, row.group, row.instance), changes)
                    val isEdit = summary.replaces.isNotEmpty()
                    val earlier = if (isEdit) vault.changes.ofGroup(row.group) else emptyList()
                    vault.outbox.commit(Packed(p.row, p.before, from, box, body, own, kept, keepDays, earlier))
                }
            }
        } catch (e: Throwable) {
            runCatching { vault.outbox.discard(id) }.exceptionOrNull()?.let(e::addSuppressed)
            throw e
        }
        vault.changed(Topic.RECORDS, Topic.OUTBOX, Topic.ROWS)
    }

    /**
     * The record with the ID that it has in its answers. A form can work that out from an answer that came only
     * after the draft was stored first, and the server takes no record that is called otherwise than its package says.
     */
    private fun RecordRow.namedBy(xml: String): RecordRow = try {
        val id = parseXml(xml).element("meta")?.element("instanceID")?.textContent?.trim()
        if (id.isNullOrEmpty()) this else copy(instance = id)
    } catch (_: BadXmlException) {
        this
    }

    private suspend fun files(): List<StoredFile> {
        val files = vault.files.list(record)
        val names = o.files ?: return files
        return names.map { name -> files.find { it.name == name } ?: throw DeviceError(Code.FILE_MISSING) }
    }

    /**
     * The instance of a record on this phone if the server has stored it with every file, and can read them. It
     * cannot if that record was for a key holder alone, whatever the form says now.
     */
    private suspend fun arrived(group: String, instance: String): String? {
        if (instance.isEmpty()) return null
        return vault.records.ofGroup(group)
            .find { it.instance == instance && it.isArrived }
            ?.instance
    }

    private val RecordRow.isArrived
        get() = state == RecordState.SENT && mode == SEALED && !gone && status in setOf("accepted", "duplicate")

    /**
     * What a record does to shared lists, and how this phone shows it. A correction changes no row that the record
     * has made or changed before: that row may have moved on since. It counts for other rows.
     */
    private suspend fun changesOf(
        row: RecordRow,
        before: List<String>,
        form: FormItem,
        xml: String
    ): Pair<List<String>, List<Change>> {
        // Finished again, it does nothing new.
        if (row.state != RecordState.DRAFT) return before to emptyList()
        val read = try {
            unlessDamaged { readEntities(vault.library.xform(row.version), xml) }
        } catch (_: BadXmlException) {
            null
        }
        // The record matters more than the lists on this phone. The server reads it again.
        if (read == null) return before to emptyList()
        val lists = if (read.isEmpty()) emptyList() else vault.library.all(ItemKind.LIST)
        val named = before.toSet()
        val changes = read.filter { nameOf(it) !in named }.groupBy { it.list }.flatMap { (name, some) ->
            // With a list that is damaged the record goes on all the same. The list comes again.
            lists.find { it.project == form.project && it.name == name }
                ?.let { unlessDamaged { vault.rows.overlay(it, some) } }.orEmpty()
        }
        return (before + read.map(::nameOf)).distinct() to changes
    }

    private fun nameOf(change: EntityChange) = "${change.list}|${change.row}"

    /** Seals the files and then the content, which names them. The content is the first part. */
    private suspend fun seal(
        xml: String,
        files: List<StoredFile>,
        known: String?,
        recipients: List<String>
    ): List<Part> {
        val parts = mutableListOf<Part>()
        val listed = files.map { file ->
            val content = vault.files.content(file.id).stream()
            if (known != null && file.from == known) {
                val sha256 = content.use { digestOf(counted(it)) }.sha256
                ContentFile(file.name, file.type, sha256, file.size, from = known)
            } else {
                val (plain, sealed) = content.use { sealPart(parts.size + 1, recipients, counted(it)) }
                parts += Part(sealed)
                ContentFile(file.name, file.type, plain.sha256, plain.size, blob = sealed.sha256)
            }
        }
        val content = writeContent(xml, listed, about(o.client))
        // The server would refuse it for good. Better to stop while it is still a draft.
        readContent(content, parts.map { it.digest }) ?: throw DeviceError(Code.UNEXPECTED)
        val (_, sealed) = sealPart(0, recipients, content.utf8().inputStream())
        if (sealed.size > MOST_CONTENT) throw DeviceError(Code.RECORD_TOO_LARGE)
        return listOf(Part(sealed)) + parts
    }

    private suspend fun sealPart(part: Int, recipients: List<String>, source: InputStream) =
        vault.outbox.sealedTo(id, part).use { sink -> seal(recipients, source, sink) }

    private fun counted(source: InputStream): InputStream = object : FilterInputStream(source) {
        override fun read(): Int = super.read().also { if (it >= 0) count(1) }

        override fun read(bytes: ByteArray, offset: Int, length: Int): Int =
            super.read(bytes, offset, length).also { if (it > 0) count(it) }

        private fun count(n: Int) {
            done += n
            o.onProgress(done, total)
        }
    }
}

private fun about(client: ClientInfo): JsonObject = buildJsonObject {
    put("app", PLATFORM)
    put("version", client.version)
    put("os", client.os)
    put("timezone", TimeZone.getDefault().id)
    put("language", client.language)
}

/** The lock for everything that makes the next package of a device; see Vault.alone(). */
internal const val CHAIN = "chain"

internal class Linked(val row: PackageRow, val before: ChainState)

/** Signs the manifest that makes a package the next one of this device's chain. Needs the lock [CHAIN]. */
internal suspend fun link(vault: Vault, new: PackageRow): Linked {
    val person = vault.personRow()
    val key = vault.phone.keys.signingKey(person.recordKey ?: throw DeviceError(Code.LOCKED))
        ?: throw DeviceError(Code.KEYS_UNAVAILABLE)
    val before = vault.outbox.chain()
    val p = new.copy(
        device = person.device,
        seq = before.seq + 1,
        state = PackageState.WAITING,
        reason = "",
        outcome = null,
        attempts = 0,
        nextAt = 0
    )
    val claims = buildJsonObject {
        put("v", 1)
        put("site", person.site)
        put("package", p.id)
        put("kind", "submission")
        put("device", person.device)
        put("account", person.account)
        put("seq", p.seq)
        put("prev", before.last)
        // When the record was finished, also in a manifest that is made anew later.
        put("iat", p.createdAt)
        put("form", p.form)
        put("version", p.version)
        put("instance", p.instance)
        if (p.replaces.isNotEmpty()) put("replaces", p.replaces)
        put("mode", p.mode)
        put("content", json(p.parts.first().digest))
        put("files", JsonArray(p.parts.drop(1).map { json(it.digest) }))
    }
    val manifest = sign(Kind.PACKAGE, claims, key)
    return Linked(p.copy(manifest = manifest, hash = signedHash(manifest)), before)
}

private fun json(d: Digest) = buildJsonObject {
    put("sha256", d.sha256)
    put("size", d.size)
}

/**
 * Makes a new manifest around sealed files that stay as they are, for a package that this vault holds
 * (contracts/osp-v1.md, section 2). Nothing is sealed again, so this needs no PIN.
 */
internal suspend fun packAnew(vault: Vault, old: PackageRow, change: (PackageRow) -> PackageRow = { it }) =
    vault.alone(CHAIN) {
        val new = change(old).copy(id = uuid(), parts = old.parts.map { it.copy(have = 0) }, auto = true)
        val p = link(vault, new)
        vault.db.write { tx ->
            // Settled a moment ago, it has no sealed bytes any more, and needs no new manifest.
            if (!Tables.outbox.has(tx, old.id) && !Tables.kept.has(tx, old.id)) return@write
            Outbox.advanceChain(tx, p.before, p.row)
            Tables.outbox.delete(tx, old.id)
            Tables.kept.delete(tx, old.id)
            Tables.outbox.put(tx, p.row)
            sendsAgain(tx, p.row)
        }
    }
