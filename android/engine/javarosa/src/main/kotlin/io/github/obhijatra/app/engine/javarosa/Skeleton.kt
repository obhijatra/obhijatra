// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.FormErrorCode
import io.github.obhijatra.app.engine.api.FormException
import org.javarosa.core.model.FormDef
import org.javarosa.xform.parse.XFormParseException
import org.javarosa.xform.parse.XFormParser
import org.kxml2.kdom.Document
import org.kxml2.kdom.Element
import org.kxml2.kdom.Node

/**
 * The part of a form that the form engine reads itself: the empty record, the types of its fields and its repeats.
 * Everything else is read by this module, which can then say what is wrong with it by name, and decide what the engine
 * is asked to do.
 */
internal class Skeleton(form: FormParts, private val repeats: Set<String>) {
    private val record: Element = EmptyRecord(form.root, repeats).completed()
    private val binds: List<Element> = form.binds.values.filter { form.has(it.ref) }.map(::bindFor)

    private fun bindFor(bind: Bind): Element {
        val element = newElement("bind", "nodeset" to bind.ref, "type" to bind.type)
        for (name in listOf("relevant", "required", "readonly")) {
            val rule = bind.setting(name) ?: continue
            if (LayoutReader.isAlways(rule)) element.setAttribute("", name, "true()")
            if (LayoutReader.isNever(rule)) element.setAttribute("", name, "false()")
        }
        return element
    }

    /** A form for one record at a time. */
    fun toFormDef(): FormDef = try {
        XFormParser(document()).parse()
    } catch (e: XFormParser.ParseException) {
        throw unusable(e)
    } catch (e: XFormParseException) {
        throw unusable(e)
    } catch (e: IllegalStateException) {
        throw unusable(e)
    }

    private fun unusable(e: Exception) =
        FormException(FormErrorCode.FORM_UNUSABLE, mapOf("reason" to (e.message ?: e.javaClass.simpleName)), e)

    private fun document(): Document {
        val instance = newElement("instance").with(record)
        val model = newElement("model").with(instance)
        for (bind in binds) model.with(bind)
        val body = html("body")
        for (group in groupsIn("")) body.with(group)
        val html =
            html("html").with(html("head").with(html("title").apply { addChild(Node.TEXT, "form") }).with(model)).with(
                body
            )
        html.setPrefix("jr", JAVAROSA)
        html.setPrefix("orx", OPENROSA)
        return Document().apply { addChild(Node.ELEMENT, html) }
    }

    /** The repeats directly inside [outer], each with those inside it. */
    private fun groupsIn(outer: String): List<Element> = repeats.filter { parentOf(it) == outer }.map { ref ->
        val repeat = newElement("repeat", "nodeset" to ref)
        for (group in groupsIn(ref)) repeat.with(group)
        newElement("group", "ref" to ref).with(repeat)
    }

    /** The way through the engine's own list of repeats to this one: repeats from the outermost, each with its place. */
    fun wayTo(repeat: String): List<Pair<String, Int>> {
        val outer = parentOf(repeat)
        val place = repeats.filter { parentOf(it) == outer }.indexOf(repeat)
        return (if (outer.isEmpty()) emptyList() else wayTo(outer)) + (repeat to place)
    }

    private fun parentOf(repeat: String): String =
        repeats.filter { repeat.startsWith("$it/") }.maxByOrNull(String::length).orEmpty()

    private fun Element.with(child: Element): Element = apply { addChild(Node.ELEMENT, child) }

    private fun html(name: String): Element = newElement(name).also { it.namespace = "http://www.w3.org/1999/xhtml" }
}
