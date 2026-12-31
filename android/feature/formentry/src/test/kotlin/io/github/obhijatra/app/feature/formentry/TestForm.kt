// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import io.github.obhijatra.app.engine.api.FormDefinition
import io.github.obhijatra.app.engine.api.FormEngine
import io.github.obhijatra.app.engine.api.FormFiles
import io.github.obhijatra.app.engine.api.FormSource

/** Writes small made-up forms in English and Bangla, the way a spreadsheet converter would. */
internal class TestForm(private val title: String = "Household survey") {
    private val data = StringBuilder()
    private val binds = StringBuilder()
    private val lists = StringBuilder()
    private val actions = StringBuilder()
    private val body = StringBuilder()
    private val words = linkedMapOf<String, Said>()
    private val names = mutableListOf<String>()
    private var recordName: String? = null

    private class Said(val en: String, val bn: String, val media: Map<String, String> = emptyMap()) {
        var guidance: Pair<String, String>? = null
    }

    private val at get() = names.joinToString("/", "/data/").removeSuffix("/").ifEmpty { "/data" }

    /** What the form calls each record: an XPath expression. */
    fun named(calculation: String) = apply { recordName = calculation }

    private fun say(id: String, en: String, bn: String, media: Map<String, String> = emptyMap()): String {
        words[id] = Said(en, bn, media)
        return "ref=\"jr:itext('$id')\""
    }

    /** Any question. [tag] is its element, [inside] what stands in it after the words. */
    fun ask(
        name: String,
        en: String,
        bn: String,
        type: String = "string",
        tag: String = "input",
        appearance: String? = null,
        hint: Pair<String, String>? = null,
        guidance: Pair<String, String>? = null,
        rules: String = "",
        attributes: String = "",
        media: Map<String, String> = emptyMap(),
        value: String = "",
        inside: String = ""
    ) = apply {
        val path = "$at/$name"
        data.append("<$name>$value</$name>")
        binds.append("<bind nodeset=\"$path\" type=\"$type\" $rules/>")
        val looks = appearance?.let { "appearance=\"$it\"" }.orEmpty()
        body.append("<$tag ref=\"$path\" $looks $attributes><label ${say("$path:label", en, bn, media)}/>")
        if (hint != null || guidance != null) {
            say("$path:hint", hint?.first.orEmpty(), hint?.second.orEmpty())
            words.getValue("$path:hint").guidance = guidance
            body.append("<hint ref=\"jr:itext('$path:hint')\"/>")
        }
        body.append(inside).append("</$tag>")
    }

    fun choose(
        name: String,
        en: String,
        bn: String,
        vararg choices: Triple<String, String, String>,
        tag: String = "select1",
        appearance: String? = null,
        rules: String = "",
        hint: Pair<String, String>? = null,
        picture: String? = null,
        sound: String? = null
    ) = ask(
        name,
        en,
        bn,
        tag = tag,
        appearance = appearance,
        rules = rules,
        hint = hint,
        inside = choices.joinToString("") { (value, english, bangla) ->
            val media = listOfNotNull(picture?.let { "image" to it }, sound?.let { "audio" to it }).toMap()
            "<item><label ${say("$at/$name/$value:label", english, bangla, media)}/><value>$value</value></item>"
        }
    )

    /** As [choose], from a list in the form that no longer offers those of [closed]. */
    fun chooseListed(
        name: String,
        en: String,
        bn: String,
        choices: Array<Triple<String, String, String>>,
        closed: Set<String>,
        tag: String = "select1",
        appearance: String? = null
    ) = apply {
        val rows = choices.joinToString("") { (value, english, bangla) ->
            say("$name-$value", english, bangla)
            "<item><itextId>$name-$value</itextId><name>$value</name><open>${if (value in closed) 0 else 1}</open></item>"
        }
        lists.append("<instance id=\"$name\"><root>$rows</root></instance>")
        val nodes = "instance('$name')/root/item[open=1]"
        val inside = "<itemset nodeset=\"$nodes\"><value ref=\"name\"/><label ref=\"jr:itext(itextId)\"/></itemset>"
        ask(name, en, bn, tag = tag, appearance = appearance, inside = inside)
    }

    /** Notes where the form is filled in, without a question. */
    fun notePlace(name: String) = apply {
        data.append("<$name/>")
        binds.append("<bind nodeset=\"$at/$name\" type=\"geopoint\"/>")
        actions.append("<odk:setgeopoint ref=\"$at/$name\" event=\"odk-instance-first-load\"/>")
    }

    fun calculate(name: String, calculation: String) = apply {
        data.append("<$name/>")
        binds.append("<bind nodeset=\"$at/$name\" type=\"string\" calculate=\"$calculation\"/>")
    }

    fun group(
        name: String,
        en: String = "",
        bn: String = "",
        appearance: String? = null,
        rules: String = "",
        inside: TestForm.() -> Unit
    ) = apply {
        val path = "$at/$name"
        binds.append("<bind nodeset=\"$path\" $rules/>")
        val looks = appearance?.let { "appearance=\"$it\"" }.orEmpty()
        body.append("<group ref=\"$path\" $looks>")
        if (en.isNotEmpty()) body.append("<label ${say("$path:label", en, bn)}/>")
        within(name) { inside() }
        body.append("</group>")
    }

    /** The form can call each entry something else: put `<output value="/data/…"/>` into its words. */
    fun repeat(
        name: String,
        en: String,
        bn: String,
        count: String? = null,
        appearance: String? = null,
        inside: TestForm.() -> Unit
    ) = apply {
        val path = "$at/$name"
        val label = "<label ${say("$path:label", en, bn)}/>"
        val fixed = count?.let { "jr:count=\"$it\" jr:noAddRemove=\"true()\"" }.orEmpty()
        val looks = appearance?.let { "appearance=\"$it\"" }.orEmpty()
        body.append("<group ref=\"$path\">$label<repeat nodeset=\"$path\" $fixed $looks>")
        within(name, isRepeat = true) { inside() }
        body.append("</repeat></group>")
    }

    private fun within(name: String, isRepeat: Boolean = false, inside: () -> Unit) {
        data.append(if (isRepeat) "<$name jr:template=\"\">" else "<$name>")
        names += name
        inside()
        names.removeAt(names.lastIndex)
        data.append("</$name>")
    }

    fun xml(): String {
        val meta = "<meta><instanceID/>${if (recordName == null) "" else "<instanceName/>"}</meta>"
        val naming = recordName?.let {
            "<bind nodeset=\"/data/meta/instanceName\" type=\"string\" calculate=\"$it\"/>"
        }.orEmpty()
        val translations =
            translation("English (en)", isBangla = false) + translation("বাংলা (bn)", isBangla = true)
        return BLANK
            .replace("{{title}}", title)
            .replace("{{words}}", translations)
            .replace("{{data}}", "$data$meta")
            .replace("{{rules}}", "$lists$binds$naming$actions")
            .replace("{{body}}", "$body")
    }

    private fun translation(language: String, isBangla: Boolean): String {
        val texts = words.entries.joinToString("") { (id, said) ->
            val guidance = said.guidance?.let { (en, bn) ->
                "<value form=\"guidance\">${if (isBangla) bn else en}</value>"
            }.orEmpty()
            val media = said.media.entries.joinToString("") { (kind, file) ->
                "<value form=\"$kind\">jr://${if (kind == "image") "images" else kind}/$file</value>"
            }
            "<text id=\"$id\"><value>${if (isBangla) said.bn else said.en}</value>$guidance$media</text>"
        }
        return "<translation lang=\"$language\"${if (isBangla) "" else " default=\"true()\""}>$texts</translation>"
    }

    suspend fun load(files: FormFiles = FormFiles.NONE): FormDefinition =
        FormEngine.find().load(FormSource(xml().toByteArray(), files))

    private companion object {
        val BLANK = TestForm::class.java.getResource("/blank-form.xml")!!.readText()
    }
}
