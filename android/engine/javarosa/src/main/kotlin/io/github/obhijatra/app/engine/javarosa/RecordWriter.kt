// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import org.javarosa.core.model.instance.TreeElement
import org.javarosa.core.model.instance.TreeReference

/** Writes the answers as XML in the ODK format. */
internal object RecordWriter {
    /** What is sent: only what applies. [replaced] is the ID of the record that this one takes the place of. */
    fun record(root: TreeElement, names: RecordNames, replaced: String?): String =
        Writing(isDraft = false, replaced).of(root, names)

    /**
     * What is kept on the phone: also answers to questions that do not apply at the moment. They come back when the
     * question does, and closing the app must not lose them.
     */
    fun draft(root: TreeElement, names: RecordNames, replaced: String?): String =
        Writing(isDraft = true, replaced).of(root, names)
}

private class Writing(private val isDraft: Boolean, private val replaced: String?) {
    private val xml = StringBuilder("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n")

    fun of(root: TreeElement, names: RecordNames): String {
        write(root, names, level = 0)
        return xml.toString()
    }

    private fun write(node: TreeElement, names: RecordNames, level: Int) {
        if (node.mult == TreeReference.INDEX_TEMPLATE || !(isDraft || node.isRelevant)) return
        xml.append('<').append(names.tag).append(names.declarations)
        for (i in 0 until node.attributeCount) {
            val name = node.getAttributeName(i)
            if (name == TEMPLATE && node.getAttributeNamespace(i) == JAVAROSA) continue
            xml.append(' ').append(names.attribute(name)).append("=\"")
            Xml.escapeAttribute(written(node, i), xml)
            xml.append('"')
        }
        xml.append('>')
        if (node.isLeaf) {
            Xml.escape(Values.written(node), xml)
        } else {
            for (i in 0 until node.numChildren) {
                val child: TreeElement = node.getChildAt(i)
                write(child, names.child(child.name), level + 1)
                if (level == META_LEVEL && node.name == "meta" && child.name == "instanceID") addReplaced(names)
            }
        }
        xml.append("</").append(names.tag).append('>')
    }

    /** Without this the server would take a correction for another record. */
    private fun addReplaced(meta: RecordNames) {
        if (replaced == null) return
        val tag = meta.child("instanceID").tag.replace("instanceID", "deprecatedID")
        xml.append('<').append(tag).append('>')
        Xml.escape(replaced, xml)
        xml.append("</").append(tag).append('>')
    }

    private fun written(node: TreeElement, attribute: Int): String {
        val at: TreeElement? =
            node.getAttribute(node.getAttributeNamespace(attribute), node.getAttributeName(attribute))
        return at?.let(Values::written).orEmpty()
    }

    private companion object {
        const val TEMPLATE = "template"
        const val META_LEVEL = 1
    }
}
