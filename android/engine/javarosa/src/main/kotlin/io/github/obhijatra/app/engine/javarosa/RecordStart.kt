// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.SessionMode
import io.github.obhijatra.app.engine.api.SessionOptions
import java.util.UUID
import org.javarosa.core.model.instance.TreeElement
import org.javarosa.core.model.instance.TreeReference
import org.kxml2.kdom.Element

/** Fills a record at its beginning and its end with what nobody types: IDs, times, the person, the phone. */
internal class RecordStart(
    private val model: FormModel,
    private val changes: RecordChanges,
    private val choices: OfferedChoices,
    private val options: SessionOptions
) {
    private val form = model.form

    /** What was taken out of the draft that this record goes on from. */
    val aside = EntriesAside()

    /** Of a correction. The form neither works it out nor writes it: see [GuardedRule] and [RecordChanges.carryOut]. */
    var correctionId: String? = null
        private set

    /** The ID of the finished record that this one takes the place of. */
    var replaced: String? = null
        private set

    fun open() {
        val record = (options.draft?.xml ?: options.record?.xml)?.let { RecordReader.parse(it, form.id) }
        if (record == null) startNew() else startFrom(record)
        if (options.mode == SessionMode.VIEW) return
        val moments = if (record == null) listOf(Moment.FIRST_LOAD, Moment.LOAD) else listOf(Moment.LOAD)
        begin(listOf(model.root), moments.flatMap { form.actionsAt(it, "/${form.rootName}") }, emptyList())
        changes.dropAllMissing()
        if (instanceId() == null) setMeta("instanceID", newId())
    }

    private fun startNew() {
        // One that stands in the form would be that of every record.
        metaNode("instanceID")?.setAnswer(null)
        for (preload in form.preloads) {
            for (node in nodesOf(preload)) {
                textFor(preload).takeIf(String::isNotEmpty)?.let { put(node, it, preload.ref) }
            }
        }
        for ((field, text) in options.prefill) {
            val ref = "/${form.rootName}/$field"
            // Two records with one ID would replace each other on the server.
            if (ref == form.instanceId) continue
            for (node in model.nodesAt(Places.refOf(ref))) put(node, text, ref)
        }
        model.workOutAll()
    }

    private fun startFrom(record: Element) {
        val reader = RecordReader(model.instance, form.fields, aside.takeIf { options.draft != null })
        reader.read(record)
        // A draft holds also what does not apply.
        val lacking = if (options.mode == SessionMode.EDIT && options.draft == null) reader.lacking else emptyList()
        lacking.forEach(::takeCountedOut)
        choices.narrowed.putAll(aside.narrowed)
        val old = RecordReader.meta(record, if (options.draft != null) "deprecatedID" else "instanceID")
        if (options.mode != SessionMode.VIEW && (options.draft == null || old != null)) {
            val own = if (options.draft != null) RecordReader.meta(record, "instanceID") else null
            correctionId = own?.takeIf { it != old } ?: newId()
        }
        form.watch.keeping = Keeping.CHANCE
        try {
            choices.arriving(listOf(model.root), model::workOutAll)
        } finally {
            form.watch.keeping = Keeping.NOTHING
        }
        if (options.mode == SessionMode.VIEW) return
        giveIds(lacking)
        correctionId?.let { setMeta("instanceID", it) }
        // Hardly any form has a field for it; the record gets one when it is written.
        if (old != null && metaNode("deprecatedID") != null) setMeta("deprecatedID", old) else replaced = old
    }

    /** The entries of counted repeats are made when their number applies, and then like all others. */
    private fun takeCountedOut(part: TreeElement) {
        val place = "${Places.generic(part.ref)}/"
        for (repeat in form.countedRepeats) {
            if (!repeat.startsWith(place)) continue
            for (node in model.nodesAt(Places.refOf(repeat.substringBeforeLast('/')), part.ref)) {
                node.removeChildren(repeat.substringAfterLast('/'))
            }
        }
    }

    /**
     * A finished record leaves out what did not apply. When a correction makes it apply after all, each repeat has the
     * first entry that the form has, without first answers, as in ODK Collect. Only the IDs of rows are made: without
     * one, the row of that entry would be lost.
     */
    private fun giveIds(parts: List<TreeElement>) {
        val ids = form.actions
            .filter { "/@" in it.ref && (Moment.NEW_REPEAT in it.moments || Moment.FIRST_LOAD in it.moments) }
            .distinctBy { it.ref }
        if (ids.isEmpty() || parts.isEmpty()) return
        changes.begin(parts) {
            for (part in parts) {
                val place = "${Places.generic(part.ref)}/"
                for (action in ids) if (action.ref.startsWith(place)) changes.carryOut(action, part.ref)
            }
        }
    }

    /** Entries that were just added to the repeat at [place]. */
    fun openEntries(place: String, entries: List<TreeElement>) =
        begin(entries, form.actionsAt(Moment.NEW_REPEAT, place), form.preloads.filter { it.ref.startsWith("$place/") })

    /** What the device puts in comes first: the form's first answers can come from it. */
    private fun begin(parts: List<TreeElement>, actions: List<FormAction>, preloads: List<Preload>) {
        if (actions.isEmpty() && preloads.isEmpty()) return
        changes.begin(parts) {
            for (part in parts) {
                for (preload in preloads) putIn(preload, part)
                for (action in actions) changes.carryOut(action, part.ref)
            }
        }
    }

    private fun putIn(preload: Preload, part: TreeElement) {
        for (node in model.nodesAt(Places.refOf(preload.ref), part.ref)) {
            textFor(preload).takeIf(String::isNotEmpty)?.let { changes.putIn(node, it) }
        }
    }

    /** The time of finishing, and what the form writes then. */
    fun finish() {
        changes.carryOut(Moment.FINISH)
        for (preload in form.preloads) {
            if (preload.source != "timestamp" || preload.setting != "end") continue
            for (node in nodesOf(preload)) changes.write(node, Values.moment(options.now()))
        }
        // A form that makes it from an answer can leave it empty, and the server takes no record without one.
        if (instanceId() == null) setMeta("instanceID", newId())
    }

    private fun nodesOf(preload: Preload): List<TreeElement> = model.nodesAt(Places.refOf(preload.ref))

    /** Before the rules are worked out for the first time. */
    private fun put(node: TreeElement, text: String, ref: String) {
        val type = form.fields[ref] ?: return
        node.setAnswer(Values.read(Xml.clean(text), type.code))
    }

    private fun textFor(preload: Preload): String = when (preload.source) {
        "timestamp" -> if (preload.setting == "start") Values.moment(options.now()) else ""
        "date" -> if (preload.setting == "today") Values.day(options.now()) else ""
        "uid" -> newId()
        "property" -> property(preload.setting)
        else -> ""
    }

    private fun property(name: String): String = when (name.substringAfter("uri:")) {
        "deviceid" -> options.device
        "username" -> options.user.name
        "email" -> options.user.email
        "phonenumber" -> options.user.phone
        else -> null
    }.orEmpty()

    fun instanceId(): String? = meta("instanceID")

    fun meta(name: String): String? = metaNode(name)?.let(Values::written)?.ifBlank { null }

    private fun metaNode(name: String): TreeElement? = model.root.getChild("meta", 0)?.getChild(name, 0)

    private fun setMeta(name: String, text: String) {
        val node = metaNode(name) ?: return
        changes.write(node, text)
        // An older form that works its ID out has done so already; the new one counts.
        if (Values.written(node) != text) node.setAnswer(Values.read(text, RuleReader.dataType("")))
    }

    private fun newId() = "uuid:${UUID.randomUUID()}"
}
