// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

/** Something that a form says in both of its languages. */
class Said(val english: String, val bangla: String)

/**
 * A small made-up form with the kinds of questions that most forms have. One question depends on the one before. Its
 * words are spelled as the server keeps them, with য় as one sign: these are what the tests look for on the screen.
 */
object WaterPoint {
    val title = Said("Water points", "পানির উৎস")
    val name = Said("Name of the place", "জায়গার নাম")
    val works = Said("Does it work?", "এটি কি কাজ করে?")
    val yes = Said("Yes, it gives water", "হ্যাঁ, পানি আসে")
    val no = Said("No", "না")
    val depth = Said("How deep is it, in metres?", "এটি কত মিটার গভীর?")
    val visited = Said("When were you there?", "আপনি কবে সেখানে গিয়েছিলেন?")
    val photo = Said("A photo of it", "এর একটি ছবি")

    /** In the order in which they are asked when it works. */
    val questions = listOf(name, works, depth, visited, photo)

    val xform = checkNotNull(javaClass.getResource("water-points.xml")).readText().replace(
        "<!--words-->",
        translation("English (en)", Said::english) + translation("বাংলা (bn)", Said::bangla)
    )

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
