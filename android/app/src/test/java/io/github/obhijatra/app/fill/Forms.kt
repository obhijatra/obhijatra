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

    /** So many wells as the first answer says, each with a name and a photo. */
    fun wells(id: String = "form-1") = form(
        id,
        "Wells of a village",
        data = """<many/><well jr:template=""><name/><photo/></well>""",
        binds = bind("many", "int") + bind("well/name", "string") + bind("well/photo", "binary"),
        body = input("many") + """<group ref="/data/well"><label ref="jr:itext('well')"/>
            <repeat nodeset="/data/well" jr:count="/data/many" jr:noAddRemove="true()">
            <input ref="/data/well/name"><label ref="jr:itext('well-name')"/></input>
            <upload ref="/data/well/photo" mediatype="image/*"><label ref="jr:itext('well-photo')"/></upload>
            </repeat></group>""",
        words = mapOf(
            "many" to ("How many wells are there?" to "কয়টি নলকূপ আছে?"),
            "well" to ("Well" to "নলকূপ"),
            "well-name" to ("Name of the well" to "নলকূপের নাম"),
            "well-photo" to ("A photo of the well" to "নলকূপের একটি ছবি")
        )
    )

    /** Puts a tree in the shared list that [visit] offers. */
    fun tree(id: String) = form(
        id,
        "New trees",
        data = "<name/><entity/>",
        binds = bind("name", "string", "entities:saveto=\"tree_name\"") +
            bind("meta/entity/@id", "string") + bind("meta/entity/label", "string", "calculate=\"/data/name\""),
        body = input("name"),
        words = mapOf("name" to ("Name of the tree" to "গাছের নাম")),
        defaults = """<setvalue event="odk-instance-first-load" ref="/data/meta/entity/@id" value="uuid()"/>"""
    ).replace("<entity/><meta>", """<meta><entity dataset="trees" create="1" id=""><label/></entity>""")

    /** Which trees of the shared list were seen, and which is the tallest. */
    fun visit(id: String) = form(
        id,
        "Visits",
        data = "<seen/><first/><said/>",
        binds = bind("seen", "string") + bind("first", "string") + bind("said", "string"),
        body = """<select ref="/data/seen"><label ref="jr:itext('seen')"/>$TREES</select>
            <select1 ref="/data/first"><label ref="jr:itext('first')"/>$TREES</select1>""" +
            input("said"),
        words = mapOf(
            "seen" to ("Which trees did you see?" to "কোন কোন গাছ দেখেছেন?"),
            "first" to ("Which is the tallest?" to "সবচেয়ে লম্বা কোনটি?"),
            "said" to ("Anything else?" to "আর কিছু?")
        ),
        more = """<instance id="trees" src="jr://file-csv/trees.csv"/>"""
    )

    private const val TREES =
        """<itemset nodeset="instance('trees')/root/item"><value ref="name"/><label ref="label"/></itemset>"""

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
        return FRAME.replace("form-id", id)
            .replace("<!--title-->", title)
            .replace("<!--words-->", translation("English (en)") { it.first } + translation("বাংলা (bn)") { it.second })
            .replace("<!--data-->", data)
            .replace("<!--more-->", more)
            .replace("<!--rules-->", binds + defaults)
            .replace("<!--body-->", body)
    }

    private val FRAME = checkNotNull(javaClass.getResource("blank-form.xml")).readText()
}
