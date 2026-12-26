// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

/** Something that a form says in both of its languages. */
class Said(val english: String, val bangla: String)

/** A small made-up form with the kinds of questions that most forms have. One question depends on the one before. */
object WaterPoint {
    val title = Said("Water points", "পানির উৎস")
    val name = Said("Name of the place", "জায়গার নাম")
    val works = Said("Does it work?", "এটি কি কাজ করে?")
    val yes = Said("Yes, it gives water", "হ্যাঁ, পানি আসে")
    val no = Said("No", "না")
    val depth = Said("How deep is it, in metres?", "এটি কত মিটার গভীর?")
    val visited = Said("When were you there?", "আপনি কবে সেখানে গিয়েছিলেন?")
    val photo = Said("A photo of it", "এর একটি ছবি")

    /** In the order in which they are asked when it works. */
    val questions = listOf(name, works, depth, visited, photo)

    val xform = """
        <h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml"
            xmlns:jr="http://openrosa.org/javarosa" xmlns:odk="http://www.opendatakit.org/xforms">
          <h:head>
            <h:title>${title.english}</h:title>
            <model odk:xforms-version="1.0.0">
              <itext>${translation("English (en)", Said::english)}${translation("বাংলা (bn)", Said::bangla)}</itext>
              <instance>
                <data id="water-points" version="1">
                  <name/><works/><depth/><visited/><photo/><meta><instanceID/><instanceName/></meta>
                </data>
              </instance>
              <bind nodeset="/data/meta/instanceID" type="string" readonly="true()" jr:preload="uid"/>
              <bind nodeset="/data/meta/instanceName" type="string" calculate="/data/name"/>
              <bind nodeset="/data/name" type="string" required="true()"/>
              <bind nodeset="/data/works" type="string" required="true()"/>
              <bind nodeset="/data/depth" type="int" relevant="/data/works = 'yes'"/>
              <bind nodeset="/data/visited" type="date"/>
              <bind nodeset="/data/photo" type="binary"/>
            </model>
          </h:head>
          <h:body>
            <input ref="/data/name"><label ref="jr:itext('name')"/></input>
            <select1 ref="/data/works"><label ref="jr:itext('works')"/>
              <item><label ref="jr:itext('yes')"/><value>yes</value></item>
              <item><label ref="jr:itext('no')"/><value>no</value></item>
            </select1>
            <input ref="/data/depth"><label ref="jr:itext('depth')"/></input>
            <input ref="/data/visited"><label ref="jr:itext('visited')"/></input>
            <upload ref="/data/photo" mediatype="image/*"><label ref="jr:itext('photo')"/></upload>
          </h:body>
        </h:html>
    """.trimIndent().trim()

    private fun translation(language: String, inIt: (Said) -> String): String {
        val words = mapOf(
            "name" to name,
            "works" to works,
            "yes" to yes,
            "no" to no,
            "depth" to depth,
            "visited" to visited,
            "photo" to photo
        )
        val texts =
            words.entries.joinToString("") { (id, it) -> """<text id="$id"><value>${inIt(it)}</value></text>""" }
        return """<translation lang="$language">$texts</translation>"""
    }
}
