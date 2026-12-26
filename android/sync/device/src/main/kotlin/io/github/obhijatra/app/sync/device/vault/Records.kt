// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.core.crypto.uuid
import io.github.obhijatra.app.sync.device.DeviceError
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
    val corrects: String? = null
)

data class OpenRecord(val answers: Answers, val summary: RecordSummary)

@Serializable
internal data class Head(
    val title: String,
    val replaces: String = "",
    /** The rows of lists that this record and its earlier revisions make or change. */
    val rows: List<String> = emptyList()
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
        val old = draft.corrects?.let { mayCorrect(it) }
        if (old == null) {
            if (library.one(ItemKind.FORM, draft.form)?.state != "open") throw DeviceError(FORM_CLOSED)
            if (appTooOld()) throw DeviceError(UPDATE_NEEDED)
        }
        // Nobody should fill in a long form and only then learn that it cannot be sealed.
        library.formNow(draft.form, draft.version)?.let { library.sealing(it) }
        val id = uuid()
        val now = c.phone.now()
        val head = Head(draft.answers.title, old?.instance.orEmpty(), old?.let(::head)?.rows.orEmpty())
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

    private suspend fun mayCorrect(id: String): RecordRow {
        val old = row(id)
        if (old == null || old.state == RecordState.DRAFT) throw DeviceError(NOT_FOUND)
        if (!open(id).summary.mayCorrect) throw DeviceError(EDIT_NOT_ALLOWED)
        return old
    }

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

    /** The answers of any record that is still on this phone. */
    suspend fun open(id: String): OpenRecord = c.off {
        val (row, waiting) = c.db.read { Tables.records.get(it, id) to Tables.outbox.by(it, "record", id) }
        if (row == null) throw DeviceError(NOT_FOUND)
        val body = body(id)
        val summary = around().summary(row, head(row), waiting.firstOrNull())
        OpenRecord(Answers(body.xml, summary.title, body.place), summary)
    }

    /** Records in the given states, newest first. */
    suspend fun list(vararg states: RecordSummary.State): List<RecordSummary> = c.off {
        val packages = c.db.read { Tables.outbox.all(it) }.associateBy { it.record }
        val around = around()
        around.records.map { (row, head) -> around.summary(row, head, packages[row.id]) }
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
        val items = library.all(ItemKind.SUBMISSION)
        c.db.write { tx ->
            val pull = Meta.pull.get(tx)
            if (pull == null || pull.open) return@write
            val rows = Tables.records.all(tx)
            val told = tell(rows, items)
            val groups = HashMap<String, String>()
            for (row in rows.filter { it.state != RecordState.DRAFT }) {
                val news = told[row.id]
                if (news != null) groups[row.group] = news.item.id
                val next = row.copy(
                    review = if (news?.about == true) news.item.state else "",
                    item = news?.item?.id ?: row.item,
                    gone = news == null && row.state == RecordState.SENT && isGone(row.item, row.receivedIn, pull)
                )
                if (next != row) Tables.records.put(tx, next)
            }
            // A record may be deleted here before its changes have been dealt with.
            val byInstance = items.associate { it.instance to it.id }
            for (row in Tables.changes.all(tx)) {
                val item = byInstance[row.instance] ?: groups[row.group] ?: row.item
                if (item != row.item) Tables.changes.put(tx, row.copy(item = item))
            }
        }
        changes.drop(items.associate { it.id to (it.lists == "done") })
    }

    /** Deletes the copies of sent records whose time has come. Works while the store is locked. */
    internal suspend fun purge() {
        val now = c.phone.now()
        val due = c.db.read { Tables.records.by(it, "state", RecordState.SENT.key) }
            .filter { it.purgeAt <= now && it.review != TO_CORRECT }
        if (due.isEmpty()) return
        drop(due.map { it.id })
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
    internal suspend fun drop(ids: List<String>) = c.db.write { tx ->
        for (id in ids) {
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

    internal suspend fun row(id: String): RecordRow? = c.db.read { Tables.records.get(it, id) }

    internal fun head(row: RecordRow): Head = c.openJson(RECORDS, row.id, Head.serializer(), row.box)

    internal fun lockHead(id: String, head: Head): ByteArray = c.lockJson(RECORDS, id, Head.serializer(), head)

    private suspend fun body(id: String): Body {
        val row = c.db.read { Tables.bodies.get(it, id) } ?: throw DeviceError(NOT_FOUND)
        return c.openJson(BODIES, id, Body.serializer(), row.box)
    }

    private fun lockBody(id: String, a: Answers) =
        BodyRow(id, c.lockJson(BODIES, id, Body.serializer(), Body(a.xml, a.place)))

    private suspend fun around() = Around(
        records = c.db.read { Tables.records.all(it) }.map { it to head(it) },
        submissions = library.all(ItemKind.SUBMISSION),
        forms = library.all(ItemKind.FORM),
        projects = library.all(ItemKind.PROJECT)
    )

    private companion object {
        const val RECORDS = "records"
        const val BODIES = "bodies"

        /** The review state in which a person has something to correct. */
        const val TO_CORRECT = "has_issues"
    }
}
