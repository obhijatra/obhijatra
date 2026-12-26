// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.fill

/** Small made-up forms. */
internal object Forms {
    /** Words, a choice on which a question depends, and a photo; in two languages. */
    fun well(id: String = "form-1") = form(
        id,
        "Water points",
        data = "<name/><works/><depth/><photo/>",
        binds = bind("name", "string", "required=\"true()\"") + bind("works", "string") +
            bind("depth", "int", "relevant=\"/data/works = 'yes'\"") + bind("photo", "binary") +
            bind("meta/instanceName", "string", "calculate=\"/data/name\""),
        body = input("name") + """<select1 ref="/data/works"><label ref="jr:itext('works')"/>
            <item><label>Yes</label><value>yes</value></item>
            <item><label>No</label><value>no</value></item></select1>""" +
            input("depth") +
            """<upload ref="/data/photo" mediatype="image/*"><label ref="jr:itext('photo')"/></upload>""",
        words = mapOf(
            "name" to ("Name of the place" to "জায়গার নাম"),
            "works" to ("Does it work?" to "এটি কি কাজ করে?"),
            "depth" to ("How deep is it?" to "এটি কত গভীর?"),
            "photo" to ("A photo of the well" to "নলকূপের একটি ছবি")
        )
    )

    /** Nothing names its records, its second answer is a secret, and the next one begins with the answer before. */
    fun plain(id: String = "form-1") = form(
        id,
        "Short form",
        data = "<secret/><village/><said/>",
        binds = bind("secret", "string") + bind("village", "string") + bind("said", "string"),
        body = """<input ref="/data/secret" appearance="masked"><label ref="jr:itext('secret')"/></input>""" +
            input("village") + input("said"),
        words = mapOf(
            "secret" to ("A secret word" to "গোপন শব্দ"),
            "village" to ("Village" to "গ্রাম"),
            "said" to ("What was said" to "কী বলা হলো")
        ),
        more = """<instance id="last-saved" src="jr://instance/last-saved"/>""",
        defaults = """<setvalue event="odk-instance-first-load" ref="/data/village"
            value="instance('last-saved')/data/village"/>"""
    )

    /** Asks for a line on a map, which the app cannot draw yet. */
    fun line(id: String, isRequired: Boolean) = form(
        id,
        "Fields",
        data = "<name/><edge/>",
        binds = bind("name", "string") + bind("edge", "geotrace", if (isRequired) "required=\"true()\"" else ""),
        body = input("name") + input("edge"),
        words = mapOf("name" to ("Name of the field" to "জমির নাম"), "edge" to ("Its edge" to "এর সীমানা"))
    )

    /** One choice out of a list that came with the form as a file. */
    fun village(id: String) = form(
        id,
        "Villages",
        data = "<village/>",
        binds = bind("village", "string"),
        body = """<select1 ref="/data/village" appearance="autocomplete"><label ref="jr:itext('village')"/>
            <itemset nodeset="instance('villages')/root/item"><value ref="name"/><label ref="label"/></itemset>
            </select1>""",
        words = mapOf("village" to ("Which village?" to "কোন গ্রাম?")),
        more = """<instance id="villages" src="jr://file-csv/villages.csv"/>"""
    )

    private fun input(name: String) = """<input ref="/data/$name"><label ref="jr:itext('$name')"/></input>"""

    private fun bind(name: String, type: String, rules: String = "") =
        """<bind nodeset="/data/$name" type="$type" $rules/>"""

    private fun form(
        id: String,
        title: String,
        data: String,
        binds: String,
        body: String,
        words: Map<String, Pair<String, String>>,
        more: String = "",
        defaults: String = ""
    ): String {
        fun translation(language: String, say: (Pair<String, String>) -> String) = words.entries.joinToString(
            "",
            "<translation lang=\"$language\">",
            "</translation>"
        ) { (name, said) -> "<text id=\"$name\"><value>${say(said)}</value></text>" }
        return """<h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml"
            xmlns:jr="http://openrosa.org/javarosa" xmlns:odk="http://www.opendatakit.org/xforms">
            <h:head><h:title>$title</h:title><model odk:xforms-version="1.0.0"><itext>
            ${translation("English (en)") { it.first }}${translation("বাংলা (bn)") { it.second }}</itext>
            <instance><data id="$id" version="1">$data<meta><instanceID/><instanceName/></meta></data></instance>$more
            $binds<bind nodeset="/data/meta/instanceID" type="string" readonly="true()" jr:preload="uid"/>$defaults
            </model></h:head><h:body>$body</h:body></h:html>"""
    }
}
