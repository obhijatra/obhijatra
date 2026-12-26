// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.FormErrorCode
import io.github.obhijatra.app.engine.api.FormException
import java.net.URLDecoder
import org.javarosa.core.model.instance.FormInstance
import org.javarosa.core.model.instance.TreeElement
import org.kxml2.kdom.Element

/** One list of the form: `<instance id="…">` beside the record. */
internal class ListSource private constructor(val file: String?, private val build: () -> TreeElement) {
    fun build(): TreeElement = build.invoke()

    companion object {
        private const val LAST_SAVED = "jr://instance/last-saved"

        fun isLastSaved(instance: Element): Boolean = instance.setting("src")?.startsWith(LAST_SAVED) == true

        fun of(file: String?, table: () -> ListTable) = ListSource(file) { table().asRoot() }

        fun of(instance: Element, files: ListFiles): ListSource {
            val file = instance.setting("src")?.let(::fileName)
            return when {
                file == null -> ListSource(null) {
                    XmlLists.rootOf(instance.elements.firstOrNull() ?: newElement("root"))
                }

                file.endsWith(".xml", ignoreCase = true) -> ListSource(null) { files.tree(file) }

                else -> of(file) { files.table(file) }
            }
        }
    }
}

/** The lists that the rules of a form can ask for, by the name they ask with. */
internal class ListSources(form: FormParts, private val files: ListFiles) {
    private val sources = LinkedHashMap<String, ListSource>()
    private val built = HashMap<String, FormInstance>()

    /** Names of the lists that are the record finalised last. */
    val lastSaved: Set<String>

    init {
        val lists = form.model.elementsNamed("instance").drop(1)
        for (list in lists) list.setting("id")?.let { sources[it] = ListSource.of(list, files) }
        lastSaved = lists.filter(ListSource::isLastSaved).mapNotNull { it.setting("id") }.toSet()
    }

    fun has(name: String): Boolean = name in sources

    /** Adds a list that the form asks for in another way than the engine knows. */
    fun add(name: String, file: String, table: () -> ListTable) {
        sources[name] = ListSource.of(file, table)
    }

    /** A list that is rows and columns in a file must have [column]; without it there would be no choices. */
    fun mustHaveColumn(name: String, column: String) {
        val file = sources[name]?.file ?: return
        if (tableOf(name)?.has(column) != false) return
        val reason = "it has no column \"$column\""
        throw FormException(FormErrorCode.FORM_FILE_UNREADABLE, mapOf("name" to file, "reason" to reason))
    }

    /** Null when the list is not rows and columns. */
    private fun tableOf(name: String): ListTable? = instance(name).root.let { (it as? TableRoot)?.table }

    private fun instance(name: String): FormInstance =
        built.getOrPut(name) { instanceOf(name, sources.getValue(name).build()) }

    fun mustHave(name: String) {
        if (!has(name)) throw FormParts.incomplete("the list \"$name\"")
    }

    fun table(file: String): ListTable = files.table(file)

    /** Every list but the last record, read. Those from files are looked at whether or not a rule needs them. */
    fun buildAll(): List<FormInstance> = (sources.keys - lastSaved).map(::instance)

    companion object {
        fun instanceOf(name: String, root: TreeElement): FormInstance {
            val instance = FormInstance(root, name)
            instance.name = name
            instance.root.instanceName = name
            return instance
        }
    }
}

/** `jr://images/Tin%20roof.jpg` is the form's file "Tin roof.jpg". It is never used as a path. */
internal fun fileName(address: String): String {
    val name = address.replace(ADDRESS, "")
    if ('%' !in name) return name
    return try {
        URLDecoder.decode(name.replace("+", "%2B"), "UTF-8")
    } catch (_: IllegalArgumentException) {
        name
    }
}

private val ADDRESS = Regex("""^jr://[^/]*/""")

/** A question whose choices are asked for in a way that is not supported. */
internal fun unsupportedChoices(ref: String, wording: String): FormException {
    val reason = "the choices of \"${Places.field(ref)}\" use $wording"
    return FormException(FormErrorCode.FORM_UNUSABLE, mapOf("reason" to reason))
}
