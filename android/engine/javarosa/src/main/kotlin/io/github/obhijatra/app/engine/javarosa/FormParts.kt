// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.FormErrorCode
import io.github.obhijatra.app.engine.api.FormException
import org.kxml2.kdom.Document
import org.kxml2.kdom.Element

/** What a form says about one of its fields, as written. */
internal class Bind(val ref: String, val element: Element?) {
    /** Without the prefix: `xsd:int` and `int` are the same type. */
    var type: String = setting("type").orEmpty().substringAfterLast(':').let { OTHER_NAMES[it] ?: it }

    fun setting(name: String, namespace: String = ""): String? = element?.setting(name, namespace)

    private companion object {
        val OTHER_NAMES = mapOf("integer" to "int", "long" to "int", "double" to "decimal", "float" to "decimal")
    }
}

/** The places of a form's XML that everything else is read from. */
internal class FormParts(document: Document) {
    private val html: Element = document.rootElement
    private val head: Element? = html.first("head")
    val model: Element = head?.first("model") ?: throw incomplete("the model")

    /** The empty record. */
    val root: Element = model.first("instance")?.elements?.firstOrNull() ?: throw incomplete("the main instance")
    val body: Element = html.first("body") ?: throw incomplete("the body")
    val id: String = root.setting("id") ?: throw incomplete("the form ID")
    val version: String = root.attribute("version") ?: root.attribute("version", OPENROSA).orEmpty()
    val title: String = head?.first("title")?.words?.trim().orEmpty()

    /** Every node of the record that is not a group, and every group, by its path. */
    val leaves = LinkedHashSet<String>()
    val groups = LinkedHashSet<String>()
    val binds = LinkedHashMap<String, Bind>()

    init {
        collectAgain()
        for (element in model.elementsNamed("bind")) {
            val ref = element.setting("nodeset")?.let(XPath::withoutPrefixes) ?: continue
            binds[ref] = Bind(ref, element)
        }
    }

    /** After something was added to the empty record. */
    fun collectAgain() {
        leaves.clear()
        groups.clear()
        collect(root, "/${root.name}")
    }

    private fun collect(element: Element, path: String) {
        val inside = element.elements
        if (inside.isEmpty()) leaves.add(path) else groups.add(path)
        for (child in inside) collect(child, "$path/${child.name}")
        for (i in 0 until element.attributeCount) leaves.add("$path/@${element.getAttributeName(i)}")
    }

    fun has(path: String): Boolean = path in leaves || path in groups

    /** The field that an action of the form fills in; it can name a rule about the field instead. */
    fun targetOf(action: Element): String? =
        refOf(action) ?: action.setting("bind")?.let { id -> binds.values.find { it.setting("id") == id }?.ref }

    /** The controls, groups and repeats, in the order of the file. */
    fun inBody(vararg names: String): List<Element> = body.everythingInside().filter { it.name in names }

    fun bindOf(ref: String): Bind = binds.getOrPut(ref) { Bind(ref, null) }

    companion object {
        fun incomplete(what: String) = FormException(FormErrorCode.FORM_INCOMPLETE, mapOf("what" to what))

        /** Where a control, a group or a repeat stands in the record; null when it only stands on the screen. */
        fun refOf(element: Element): String? =
            (element.setting("ref") ?: element.setting("nodeset"))?.let(XPath::withoutPrefixes)
    }
}
