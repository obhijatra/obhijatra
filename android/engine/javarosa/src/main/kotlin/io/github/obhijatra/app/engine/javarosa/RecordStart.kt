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
    private val options: SessionOptions
) {
    private val form = model.form

    /** What was taken out of the draft that this record goes on from. */
    val aside = EntriesAside()

    /** The ID of the finished record that this one takes the place of. */
    var replaced: String? = null
        private set

    fun open() {
        val record = (options.draft?.xml ?: options.record?.xml)?.let { RecordReader.parse(it, form.id) }
        if (record == null) startNew() else startFrom(record)
        if (options.mode == SessionMode.VIEW) return
        if (record == null) changes.carryOut(Moment.FIRST_LOAD)
        changes.carryOut(Moment.LOAD)
        changes.dropAllMissing()
        if (instanceId() == null) setMeta("instanceID", newId())
    }

    private fun startNew() {
        for (preload in form.preloads) for (node in nodesOf(preload)) fill(node, preload)
        for ((field, text) in options.prefill) {
            val ref = "/${form.rootName}/$field"
            // Two records with one ID would replace each other on the server.
            val type = form.fields[ref]
            if (type == null || ref == form.instanceId) continue
            for (node in model.nodesAt(Places.refOf(ref))) node.setAnswer(Values.read(Xml.clean(text), type.code))
        }
        model.workOutAll()
    }

    private fun startFrom(record: Element) {
        RecordReader(model.instance, form.fields, aside.takeIf { options.draft != null }).read(record)
        form.watch.keeping = Keeping.CHANCE
        try {
            changes.takeIn(listOf(model.root), model::workOutAll)
        } finally {
            form.watch.keeping = Keeping.NOTHING
        }
        if (options.mode == SessionMode.VIEW) return
        val old = RecordReader.meta(record, if (options.draft != null) "deprecatedID" else "instanceID")
        if (options.draft == null) setMeta("instanceID", newId())
        // Hardly any form has a field for it; the record gets one when it is written.
        if (old != null && metaNode("deprecatedID") != null) setMeta("deprecatedID", old) else replaced = old
    }

    /** An entry that was just added. */
    fun openEntry(entry: TreeElement) {
        val place = Places.generic(entry.ref)
        for (preload in form.preloads.filter { it.ref.startsWith("$place/") }) {
            for (node in model.nodesAt(Places.refOf(preload.ref), entry.ref)) {
                fill(node, preload)
                model.workOut(node.ref)
            }
        }
        for (action in form.actions) {
            if (Moment.NEW_REPEAT in action.moments &&
                "${action.ref}/".startsWith("$place/")
            ) {
                changes.carryOut(action, entry.ref)
            }
        }
    }

    /** The time of finishing, and what the form writes then. */
    fun finish() {
        changes.carryOut(Moment.FINISH)
        for (preload in form.preloads) {
            if (preload.source != "timestamp" || preload.setting != "end") continue
            for (node in nodesOf(preload)) changes.write(node, Values.moment(options.now()))
        }
    }

    private fun nodesOf(preload: Preload): List<TreeElement> = model.nodesAt(Places.refOf(preload.ref))

    private fun fill(node: TreeElement, preload: Preload) {
        val text = when (preload.source) {
            "timestamp" -> if (preload.setting == "start") Values.moment(options.now()) else ""
            "date" -> if (preload.setting == "today") Values.day(options.now()) else ""
            "uid" -> newId()
            "property" -> property(preload.setting)
            else -> ""
        }
        val type = form.fields[preload.ref] ?: return
        if (text.isNotEmpty()) node.setAnswer(Values.read(Xml.clean(text), type.code))
    }

    private fun property(name: String): String = when (name.substringAfter("uri:")) {
        "deviceid" -> options.device
        "username" -> options.user.name
        "email" -> options.user.email
        "phonenumber" -> options.user.phone
        else -> null
    }.orEmpty()

    fun instanceId(): String? = meta("instanceID")

    fun meta(name: String): String? = metaNode(name)?.let(Values::written)?.ifEmpty { null }

    private fun metaNode(name: String): TreeElement? = model.root.getChild("meta", 0)?.getChild(name, 0)

    private fun setMeta(name: String, text: String) {
        val node = metaNode(name) ?: return
        changes.write(node, text)
        // An older form that works its ID out has done so already; the new one counts.
        if (Values.written(node) != text) node.setAnswer(Values.read(text, RuleReader.dataType("")))
    }

    private fun newId() = "uuid:${UUID.randomUUID()}"
}
