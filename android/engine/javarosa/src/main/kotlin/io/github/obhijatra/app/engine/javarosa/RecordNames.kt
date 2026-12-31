// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import org.kxml2.kdom.Element

/**
 * How the parts of a record are written: with prefixes for what is not in the root's own namespace. Within this module
 * names have none, because forms are free to choose them.
 */
internal class RecordNames private constructor(
    /** As in `<orx:meta>`. */
    val tag: String,
    private val attributes: Map<String, String>,
    private val children: Map<String, RecordNames>,
    /** For the root: the namespaces used in it. */
    val declarations: String
) {
    fun child(name: String): RecordNames = children[name] ?: RecordNames(name, emptyMap(), emptyMap(), "")

    fun attribute(name: String): String = attributes[name] ?: name

    private class Prefixes(root: Element) {
        private val known = LinkedHashMap<String, String>()
        private val used = LinkedHashMap<String, String>()
        private val own = root.namespace.orEmpty()

        init {
            // Those of the nearest elements count first.
            var at: Any? = root
            while (at is Element) {
                collect(at)
                at = at.parent
            }
            root.everythingInside().forEach(::collect)
        }

        private fun collect(element: Element) {
            for (i in 0 until element.namespaceCount) {
                val prefix = element.getNamespacePrefix(i) ?: continue
                if (prefix.isNotEmpty()) known.putIfAbsent(element.getNamespaceUri(i), prefix)
            }
        }

        fun tag(name: String, namespace: String): String = if (namespace == own) name else qualified(name, namespace)

        /** An attribute without a prefix is in no namespace. */
        fun attribute(name: String, namespace: String): String =
            if (namespace.isEmpty()) name else qualified(name, namespace)

        private fun qualified(name: String, namespace: String): String {
            if (namespace.isEmpty()) return name
            val prefix = used.getOrPut(namespace) {
                val wanted = known[namespace] ?: if (namespace == OPENROSA) "orx" else "ns${used.size + 1}"
                if (wanted in used.values) "ns${used.size + 1}" else wanted
            }
            return "$prefix:$name"
        }

        fun declarations(): String = buildString {
            fun declare(name: String, namespace: String) {
                append(' ').append(name).append("=\"")
                Xml.escapeAttribute(namespace, this)
                append('"')
            }
            if (own.isNotEmpty()) declare("xmlns", own)
            for ((namespace, prefix) in used) declare("xmlns:$prefix", namespace)
        }
    }

    companion object {
        /** [root] is the empty record in the form, still in its place there. */
        fun of(root: Element): RecordNames {
            val prefixes = Prefixes(root)
            val names = read(root, prefixes)
            return RecordNames(names.tag, names.attributes, names.children, prefixes.declarations())
        }

        private fun read(element: Element, prefixes: Prefixes): RecordNames {
            val attributes = (0 until element.attributeCount).associate {
                val name = element.getAttributeName(it)
                name to prefixes.attribute(name, element.getAttributeNamespace(it).orEmpty())
            }
            val children = element.elements.associate { it.name to read(it, prefixes) }
            return RecordNames(prefixes.tag(element.name, element.namespace.orEmpty()), attributes, children, "")
        }
    }
}
