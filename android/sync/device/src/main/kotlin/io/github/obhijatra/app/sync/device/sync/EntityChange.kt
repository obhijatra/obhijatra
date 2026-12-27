// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import org.w3c.dom.Element

private const val ENTITIES = "http://www.opendatakit.org/xforms/entities"

/** What a record does to one row of a shared list. */
data class EntityChange(
    /** The name of the list. */
    val list: String,
    /** The ID of the row, as other forms will know it. */
    val row: String,
    val create: Boolean,
    val update: Boolean,
    val label: String,
    val values: Map<String, String>,
    /** Which row the form showed: its __version; 0 for a row that the record makes. */
    val base: Long,
    /** Its __trunkVersion, 0 when that was empty. Null from forms that do not know of it. */
    val trunk: Long?,
    /** Its __branchId, or "". */
    val branch: String
)

/**
 * A part of a form that describes one row: the whole form, a group or a repeat. [create] and [update] say what a
 * record may do at all. Whether it does is for the record to say: a form can make it depend on answers.
 */
private class Rule(val at: List<String>, val create: Boolean, val update: Boolean) {
    /** Where each property comes from, seen from there. */
    val from = mutableListOf<Pair<String, List<String>>>()
}

/**
 * Reads from a finished record what it does to shared lists. The record says which row it is about, and the
 * form says what may be done to it and which answers become which properties, as the ODK entities specification has
 * it. Throws [BadXmlException].
 */
fun readEntities(xform: String, record: String): List<EntityChange> {
    if (ENTITIES !in xform) return emptyList()
    val root = parseXml(record)
    return rulesOf(xform).flatMap { rule ->
        find(listOf(root), rule.at.drop(1)).mapNotNull { changeOf(it, rule) }
    }
}

private fun rulesOf(xform: String): Collection<Rule> {
    val model = parseXml(xform).element("head")?.element("model") ?: return emptyList()
    val root = model.element("instance")?.elements()?.firstOrNull() ?: return emptyList()
    val rules = LinkedHashMap<List<String>, Rule>()

    fun look(e: Element, at: List<String>) {
        // A repeat stands in the form twice: as an example and as its first entry.
        entityOf(e)?.let { rules[at] = Rule(at, it.hasAttribute("create"), it.hasAttribute("update")) }
        for (child in e.elements()) look(child, at + child.localName)
    }
    look(root, listOf(root.localName))

    for (bind in model.elements("bind")) {
        val property = bind.getAttributeNS(ENTITIES, "saveto").ifEmpty { null } ?: continue
        val path = bind.getAttribute("nodeset").trim().split('/').drop(1)
        // The answer belongs to the nearest part around it that describes a row.
        val depth = (path.size - 1 downTo 1).firstOrNull { path.take(it) in rules } ?: continue
        rules.getValue(path.take(depth)).from += property to path.drop(depth)
    }
    return rules.values
}

private fun changeOf(part: Element, rule: Rule): EntityChange? {
    val entity = entityOf(part) ?: return null
    val list = entity.getAttribute("dataset")
    val row = rowId(entity.getAttribute("id"))
    val create = rule.create && entity.isTrue("create")
    val update = rule.update && entity.isTrue("update")
    if (list.isEmpty() || row.isEmpty() || (!create && !update)) return null
    val values = LinkedHashMap<String, String>()
    for ((property, path) in rule.from) {
        // An empty answer empties the property; one that does not count for this record is not there.
        find(listOf(part), path).firstOrNull()?.let { values[property] = it.textContent }
    }
    return EntityChange(
        list = list,
        row = row,
        create = create,
        update = update,
        label = entity.element("label")?.textContent.orEmpty().trim(),
        values = values,
        base = if (update) versionOf(entity.getAttribute("baseVersion")) else 0,
        trunk = if (update && entity.hasAttribute("trunkVersion")) {
            versionOf(entity.getAttribute("trunkVersion"))
        } else {
            null
        },
        branch = entity.getAttribute("branchId").trim()
    )
}

private val number = Regex("[0-9]{1,15}")

private fun versionOf(text: String): Long = text.trim().takeIf(number::matches)?.toLong() ?: 0

private fun entityOf(e: Element): Element? = e.element("meta")?.element("entity")

private fun Element.isTrue(name: String) = getAttribute(name).trim() in setOf("1", "true")

private fun find(from: List<Element>, path: List<String>): List<Element> =
    path.fold(from) { found, name -> found.flatMap { it.elements(name) } }

/** Forms may write "uuid:" in front of an ID and use capitals; the server keeps neither. */
private fun rowId(id: String) = id.trim().lowercase().removePrefix("uuid:")
