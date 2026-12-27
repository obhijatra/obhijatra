// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.core.crypto.uuid
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code.DAMAGED
import io.github.obhijatra.app.sync.device.DeviceError.Code.EDIT_NOT_ALLOWED
import io.github.obhijatra.app.sync.device.DeviceError.Code.FORM_CLOSED
import io.github.obhijatra.app.sync.device.DeviceError.Code.FORM_NOT_READY
import io.github.obhijatra.app.sync.device.DeviceError.Code.NOT_A_DRAFT
import io.github.obhijatra.app.sync.device.DeviceError.Code.NOT_FOUND
import io.github.obhijatra.app.sync.device.DeviceError.Code.OPEN_ELSEWHERE
import io.github.obhijatra.app.sync.device.DeviceError.Code.UPDATE_NEEDED
import io.github.obhijatra.app.sync.device.phone.Writer
import io.github.obhijatra.app.sync.device.sync.FormItem
import io.github.obhijatra.app.sync.device.sync.ItemKind
import io.github.obhijatra.app.sync.device.unlessDamaged
import java.util.concurrent.ConcurrentHashMap
import kotlinx.serialization.Serializable

/** What the form pages put in and get back. */
data class Answers(
    /** The record as XML, exactly as the form engine wrote it. */
    val xml: String,
    /** What to call the record in lists; may contain answers, so it is encrypted like them. */
    val title: String,
    /** Where the person was in the form, in the form pages' own words. Kept as given. */
    val place: String? = null
)

data class NewDraft(
    val form: String,
    val version: String,
    val instance: String,
    val answers: Answers,
    /** The record that this one corrects; see [RecordSummary.mayCorrect]. Its files are copied. */
    val corrects: String? = null,
    /**
     * From [Library.begin] or [Records.toCorrect], for somebody who has the form open. They have begun already, so
     * nobody asks again whether they may: what the office has changed since then must not cost them their answers.
     */
    val begun: OpenForm? = null
)

data class OpenRecord(val answers: Answers, val summary: RecordSummary)

@Serializable
internal data class Head(
    val title: String,
    val replaces: String = "",
    /** The rows of lists that this record and its earlier revisions make or change. */
    val rows: List<String> = emptyList(),
    /** What the form was called when the record, or the first revision of it, was begun; see [Trust.decide]. */
    val form: FormName? = null
)

@Serializable
internal class Body(val xml: String, val place: String?)

class Records internal constructor(
    private val c: VaultContext,
    private val files: Files,
    private val library: Library,
    private val changes: Changes
) {
    private val held = ConcurrentHashMap.newKeySet<String>()

    /**
     * Starts a record and returns its ID. Throws FORM_CLOSED when the form takes no new ones, UPDATE_NEEDED when
     * this version of the app is too old for new ones, KEYS_NOT_ACCEPTED while the person has not accepted the keys
     * of an end-to-end encrypted form, and EDIT_NOT_ALLOWED for a correction that the server would not take.
     */
    suspend fun create(draft: NewDraft): String = c.off {
        val old = draft.corrects?.let { finished(it) }
        val before = old?.let(::head)
        val open = draft.begun?.takeIf { it.isOpen && it.version == draft.version }
        val form = if (open == null) mayBegin(draft, before) else open.form
        val id = uuid()
        val now = c.phone.now()
        val head = before?.copy(title = draft.answers.title, replaces = old.instance)
            ?: Head(draft.answers.title, form = form)
        val row = RecordRow(
            id = id,
            state = RecordState.DRAFT,
            form = draft.form,
            version = draft.version,
            instance = draft.instance,
            createdAt = now,
            updatedAt = now,
            group = old?.group ?: id,
            box = lockHead(id, head)
        )
        val body = lockBody(id, draft.answers)
        // The files come first: a draft that lacks some of the photos of the record it corrects must never be
        // seen. If the app dies in between, the copies are swept up as litter.
        c.writing.write {
            if (old != null) files.copyAll(old.id, old.instance, id)
            c.db.write { tx ->
                if (!Tables.versions.has(tx, draft.version)) throw DeviceError(FORM_NOT_READY)
                Tables.records.put(tx, row)
                Tables.bodies.put(tx, body)
            }
        }
        c.changed(Topic.RECORDS)
        id
    }

    /** Throws if the person may not begin this. Returns what its form is called now. */
    private suspend fun mayBegin(draft: NewDraft, before: Head?): FormName? {
        if (draft.corrects != null) {
            if (!open(draft.corrects).summary.mayCorrect) throw DeviceError(EDIT_NOT_ALLOWED)
        } else {
            if (library.one(ItemKind.FORM, draft.form)?.state != "open") throw DeviceError(FORM_CLOSED)
            if (appTooOld()) throw DeviceError(UPDATE_NEEDED)
        }
        // Nobody should fill in a long form and only then learn that it cannot be sealed.
        val form = library.formNow(draft.form, draft.version)
        form?.let { library.sealing(it, before?.form) }
        return form?.formName
    }

    private suspend fun finished(id: String): RecordRow =
        row(id)?.takeIf { it.state != RecordState.DRAFT } ?: throw DeviceError(NOT_FOUND)

    /**
     * Keeps a finished record here, and the form that it was filled with, for somebody who opens it to correct it:
     * until they have changed something there is no draft, and its time may come meanwhile.
     */
    suspend fun toCorrect(id: String): OpenForm = library.hold(finished(id).version, id)

    /** True when the administrator wants a newer app for new records. */
    suspend fun appTooOld(): Boolean = isOlder(c.app, library.policy().minApp)

    /** Saves a draft as it is now. Returns when it is on the disk. */
    suspend fun save(id: String, answers: Answers) {
        val (head, body) = c.off {
            lockHead(id, head(draft(id)).copy(title = answers.title)) to lockBody(id, answers)
        }
        c.db.write { tx ->
            val now = Tables.records.get(tx, id)
            if (now?.state != RecordState.DRAFT) throw DeviceError(NOT_A_DRAFT)
            Tables.records.put(tx, now.copy(updatedAt = c.phone.now(), box = head))
            Tables.bodies.put(tx, body)
        }
        c.changed(Topic.RECORDS)
    }

    /** The answers of any record that is still on this phone. Throws DAMAGED if they cannot be read any more. */
    suspend fun open(id: String): OpenRecord = c.off {
        val summary = summary(id)
        if (summary.damaged) throw DeviceError(DAMAGED)
        val body = body(id)
        OpenRecord(Answers(body.xml, summary.title, body.place), summary)
    }

    /** What a list shows of one record, also if its answers cannot be read any more. */
    suspend fun summary(id: String): RecordSummary = c.off {
        val progress = c.ledger().progress
        val known = c.records()
        val record = known.records[id] ?: throw DeviceError(NOT_FOUND)
        // They only say whether it may be corrected, and come again if they are damaged.
        val form = unlessDamaged { library.one(ItemKind.FORM, record.row.form) }
        val project = form?.let { unlessDamaged { library.one(ItemKind.PROJECT, it.project) } }
        Around(known, progress, listOfNotNull(form), listOfNotNull(project))
            .summaries(known.records.of(record.row.group)).first { it.id == id }
    }

    /** Who will be able to open a record that is finished now, or a correction of it; null if that is not known. */
    suspend fun sealing(id: String): Sealing? = c.off {
        val row = row(id) ?: throw DeviceError(NOT_FOUND)
        library.sealingNow(row.form, row.version, head(row).form)
    }

    /** Records in the given states, newest first. */
    suspend fun list(vararg states: RecordSummary.State): List<RecordSummary> = c.off {
        // What waits comes first: one that is sent in this moment then counts as sent.
        val progress = c.ledger().progress
        val known = c.records()
        val around = Around(known, progress, library.all(ItemKind.FORM), library.all(ItemKind.PROJECT))
        known.records.groups.values.flatMap(around::summaries)
            .filter { it.state in states }
            .sortedWith(compareByDescending<RecordSummary> { it.updatedAt }.thenByDescending { it.id })
    }

    /** Deletes a draft with its files. Finished records cannot be deleted by hand. */
    suspend fun discard(id: String) {
        c.db.write { tx ->
            val row = Tables.records.get(tx, id) ?: return@write
            if (row.state != RecordState.DRAFT) throw DeviceError(NOT_A_DRAFT)
            delete(tx, id)
        }
        c.changed(Topic.RECORDS)
    }

    /** Lets one screen at a time work on a draft: closing lets go of it. Throws OPEN_ELSEWHERE. */
    fun hold(id: String): AutoCloseable {
        if (!held.add(id)) throw DeviceError(OPEN_ELSEWHERE)
        var letGo = false
        return AutoCloseable {
            // Closed twice, it must not let go of somebody else's.
            if (!letGo) held.remove(id)
            letGo = true
        }
    }

    /**
     * Notes what the newest pull said about sent records, readable without the key: what the office decided, so
     * that [purge] can leave alone what the person still has to correct, and what the server does not have any
     * more. Also drops the changes of lists that it has dealt with.
     */
    internal suspend fun noteReviews() {
        val before = c.db.read { Meta.pull.get(it) } ?: return
        if (before.open) return
        val known = c.records()
        // One of them would look as if the server did not have its record any more.
        if (!known.isWhole) return c.fetchAllAgain()
        val told = HashMap<String, Told>()
        // By group, as a record may be deleted here before its changes have been dealt with.
        val items = HashMap<String, String>()
        for ((name, group) in known.records.groups) {
            val news = tell(group.map { it.row }, known::itemOf)
            told += news
            group.lastOrNull { it.row.state != RecordState.DRAFT }?.let { last ->
                news[last.row.id]?.let { items[name] = it.item.id }
            }
        }

        fun itemOf(row: ChangeRow) =
            (listOf(row.instance) + row.later).firstNotNullOfOrNull(known::itemOf)?.id ?: items[row.group]
        val records = known.records.values.map { it.row }.filter { noted(it, told[it.id], before) != it }
        val others = changes.withOtherItem(::itemOf)
        if (records.isNotEmpty() || others.isNotEmpty()) {
            c.db.write { tx ->
                val pull = Meta.pull.get(tx)
                if (pull == null || pull.open) return@write
                // Written as they are now, which may be another way than a moment ago.
                for ((id) in records) {
                    Tables.records.get(tx, id)?.let { Tables.records.put(tx, noted(it, told[id], pull)) }
                }
                for ((record, n) in others) {
                    val row = Tables.changes.get(tx, record, n) ?: continue
                    Tables.changes.put(tx, row.copy(item = itemOf(row) ?: row.item))
                }
            }
        }
        changes.drop { item -> known.item(item)?.let { it.lists == "done" } }
    }

    private fun noted(row: RecordRow, told: Told?, pull: PullState): RecordRow = if (row.state == RecordState.DRAFT) {
        row
    } else {
        row.copy(
            review = if (told?.about == true) told.item.state else "",
            item = told?.item?.id ?: row.item,
            gone = told == null && row.state == RecordState.SENT && isGone(row.item, row.receivedIn, pull)
        )
    }

    /** Deletes the copies of sent records whose time has come. Works while the store is locked. */
    internal suspend fun purge() {
        val now = c.phone.now()
        val due = c.ledger().due(now).ifEmpty { return }
        // One that the person has sent once more in this moment is not deleted, nor one that they have open.
        drop(due) { row -> !library.isBeingCorrected(row.id) && row.goesAt.let { it != null && it <= now } }
        c.changed(Topic.RECORDS)
    }

    /**
     * Takes over a record from another store of the same person, with its files and the form version it was filled
     * with. What is here already stays as it is. Needs the write lock.
     */
    internal suspend fun take(
        from: Records,
        row: RecordRow,
        order: (theirs: Long) -> Long,
        change: (RecordRow) -> RecordRow
    ) = c.off {
        val known = row(row.id) != null
        if (!known) for (file in from.files.list(row.id)) files.take(from.files, file, file.id, row.id)
        val moved = change(row).copy(box = lockHead(row.id, from.head(row)))
        val body = from.body(row.id).let { lockBody(row.id, Answers(it.xml, "", it.place)) }
        library.alone {
            library.takeVersion(from.library, row.version, order)
            c.db.write { tx ->
                if (Tables.records.has(tx, row.id)) return@write
                Tables.records.put(tx, moved)
                Tables.bodies.put(tx, body)
            }
        }
    }

    /** Deletes records with everything that belongs to them, but for packages that wait to be sent. */
    internal suspend fun drop(ids: List<String>, only: (RecordRow) -> Boolean = { true }) = c.db.write { tx ->
        for (id in ids) {
            if (Tables.records.get(tx, id)?.let(only) == false) continue
            for (p in Tables.kept.by(tx, "record", id)) {
                Tables.kept.delete(tx, p.id)
                Tables.sealed.delete(tx, p.bytes)
            }
            delete(tx, id)
        }
    }

    private fun delete(tx: Writer, id: String) {
        Files.deleteOf(tx, id)
        Tables.bodies.delete(tx, id)
        Tables.records.delete(tx, id)
    }

    /** The version of the form that the record was filled with. */
    internal suspend fun formOf(id: String): FormItem =
        row(id)?.let { library.version(it.version) } ?: throw DeviceError(FORM_NOT_READY)

    internal suspend fun draft(id: String): RecordRow {
        val row = row(id) ?: throw DeviceError(NOT_FOUND)
        return if (row.state == RecordState.DRAFT) row else throw DeviceError(NOT_A_DRAFT)
    }

    /** The records that corrected each other here. */
    internal suspend fun ofGroup(group: String): List<RecordRow> = c.records().records.of(group).map { it.row }

    internal suspend fun row(id: String): RecordRow? = c.db.read { Tables.records.get(it, id) }

    internal fun head(row: RecordRow): Head = c.openHead(row)

    internal fun lockHead(id: String, head: Head): ByteArray = c.lockHead(id, head)

    private suspend fun body(id: String): Body {
        val row = c.db.read { Tables.bodies.get(it, id) } ?: throw DeviceError(NOT_FOUND)
        return c.openJson(BODIES, id, Body.serializer(), row.box)
    }

    internal fun lockBody(id: String, a: Answers) =
        BodyRow(id, c.lockJson(BODIES, id, Body.serializer(), Body(a.xml, a.place)))

    private companion object {
        const val BODIES = "bodies"
    }
}
