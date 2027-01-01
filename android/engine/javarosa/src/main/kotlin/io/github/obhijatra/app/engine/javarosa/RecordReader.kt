// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.FormErrorCode
import io.github.obhijatra.app.engine.api.FormException
import org.javarosa.core.model.instance.FormInstance
import org.javarosa.core.model.instance.TreeElement
import org.javarosa.core.model.instance.TreeReference
import org.kxml2.kdom.Element

/** Puts the answers of a draft or a finished record into the empty record of the form. */
internal class RecordReader(
    private val instance: FormInstance,
    private val fields: Map<String, FieldType>,
    /** For a draft: gets the entries that were taken out of it. */
    private val aside: EntriesAside? = null
) {
    private var entries = 0

    /** Groups that the form has and the record does not, because they did not apply or are new. */
    val lacking = ArrayList<TreeElement>()

    /**
     * What the record does not have stays as the form has it: the form may be newer than the record. What the form does
     * not have is left out. Entries are as many as the record has.
     */
    fun read(record: Element) = fill(instance.root, record, instance.root)

    /** [inForm] is what the form itself has in this place, also within one of the entries that it has there. */
    private fun fill(node: TreeElement, from: Element, inForm: TreeElement?) {
        for (i in 0 until node.attributeCount) {
            val name = node.getAttributeName(i)
            if (node === instance.root && name in OF_THE_FORM) continue
            val text = valueOf(from, name) ?: continue
            node.setAttribute(node.getAttributeNamespace(i), name, Xml.clean(text))
        }
        if (node.isLeaf) {
            val type = fields[Places.generic(node.ref)]?.code ?: return
            node.setAnswer(Values.read(Xml.clean(from.words), type))
            val narrowed: String? = from.getAttributeValue(EntriesAside.NAMESPACE, EntriesAside.NARROWED)
            narrowed?.let(Narrowing::read)?.let { aside?.narrowed?.put(node, it) }
            return
        }
        val (apart, inside) = from.elements.partition { it.namespace == EntriesAside.NAMESPACE }
        val given = inside.groupBy { it.name }
        for (name in node.names()) {
            val elements = given[name].orEmpty()
            val template: TreeElement? = node.getChild(name, TreeReference.INDEX_TEMPLATE)
            if (template != null) {
                setEntries(node, template, elements, inForm)
                setAside(node, template, apart.flatMap { it.elementsNamed(name) }, after = elements.size)
            } else {
                val own: TreeElement = checkNotNull(node.getChild(name, 0))
                if (elements.isNotEmpty()) {
                    fill(own, elements[0], inForm?.getChild(name, 0))
                } else if (!own.isLeaf) {
                    inForm?.getChild(name, 0)?.takeIf { it !== own }?.let { copyInto(own, it) }
                    lacking.add(own)
                }
            }
        }
    }

    /** An attribute with this name, in whatever namespace. */
    private fun valueOf(from: Element, name: String): String? =
        (0 until from.attributeCount).firstOrNull { from.getAttributeName(it) == name }?.let(from::getAttributeValue)

    /** An entry is made from the first one; what the form has in the second is something else. */
    private fun copyInto(group: TreeElement, inForm: TreeElement) {
        for (child in Entries.childrenOf(group)) group.removeChild(child)
        for (child in Entries.childrenOf(inForm.deepCopy(true))) group.addChild(child)
    }

    private fun setEntries(parent: TreeElement, template: TreeElement, elements: List<Element>, inForm: TreeElement?) {
        entries += elements.size
        // A draft was in this phone's memory already. It can have a few more, with those that are set aside.
        if (aside == null && entries > Entries.MOST_IN_ALL) {
            // To leave the rest out would lose answers without a word.
            val field = Places.field(Places.generic(template.ref))
            throw FormException(
                FormErrorCode.REPEAT_FULL,
                mapOf("field" to field, "most" to Entries.MOST_IN_ALL.toString())
            )
        }
        val own = List(elements.size) { inForm?.getChild(template.name, it) }
        parent.removeChildren(template.name)
        elements.forEachIndexed { i, element ->
            val entry = Entries.copyOf(template, i)
            parent.addChild(entry)
            fill(entry, element, own[i])
        }
    }

    private fun setAside(parent: TreeElement, template: TreeElement, elements: List<Element>, after: Int) {
        val entries = elements.mapIndexed { i, element ->
            val entry = Entries.copyOf(template, after + i)
            entry.setParent(parent)
            fill(entry, element, null)
            entry
        }
        aside?.put(parent, template.name, entries)
    }

    companion object {
        /** The record gets those of the form that is open now. */
        private val OF_THE_FORM = setOf("id", "version")

        private fun TreeElement.names(): Set<String> = (0 until numChildren).map { getChildAt(it).name }.toSet()

        /** Reads a record of the form [id]. */
        fun parse(xml: String, id: String): Element {
            val root = Xml.read(xml, FormErrorCode.RECORD_NOT_XML).rootElement
            val found = root.attribute("id") ?: root.name
            if (found == id) return root
            throw FormException(FormErrorCode.RECORD_WRONG_FORM, mapOf("found" to found, "expected" to id))
        }

        /** What a record says about itself, whatever prefix its `meta` has. */
        fun meta(record: Element, name: String): String? =
            record.first("meta")?.first(name)?.words?.trim()?.ifEmpty { null }
    }
}
