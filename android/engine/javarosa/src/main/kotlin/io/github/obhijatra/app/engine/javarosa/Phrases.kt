// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Language
import io.github.obhijatra.app.engine.api.Media
import org.kxml2.kdom.Element
import org.kxml2.kdom.Node

/** A piece of a text of the form: words, or a value worked out by a rule. */
internal sealed interface Piece {
    class Words(val text: String) : Piece

    class Shown(val rule: GuardedRule) : Piece
}

/** A text of the form in one language. */
internal class Wording(val pieces: List<Piece>) {
    /** Null when a value stands in it, which can differ each time. */
    val fixed: String? = if (pieces.all { it is Piece.Words }) {
        pieces.joinToString("") { (it as Piece.Words).text }
    } else {
        null
    }
}

/** A text of the form: written where it is used, or in the form's table of translations. */
internal sealed interface Phrase {
    class Written(val wording: Wording) : Phrase

    class Listed(val id: String) : Phrase
}

/** What the form has under one text ID in one language. */
internal class TextForms(val words: Wording?, val guidance: Wording?, val media: Media)

internal class Translations(private val byLanguage: Map<String, Map<String, TextForms>>, languages: List<Language>) {
    private val default = languages.firstOrNull { it.isDefault }?.name.orEmpty()

    fun find(id: String, language: String): TextForms? = byLanguage[language]?.get(id) ?: byLanguage[default]?.get(id)

    /** The words without anything worked out, in the form's own language, for what is settled when it is opened. */
    fun fixedWords(id: String): String = find(id, default)?.words?.fixed.orEmpty().trim()
}

/** Reads the texts of a form with the rules in them. */
internal class PhraseReader(private val rules: RuleReader) {
    /** The label or hint inside [around], a control or group at [ref]. */
    fun inside(around: Element, name: String, ref: String): Phrase? {
        val element = around.first(name) ?: return null
        val source = element.setting("ref") ?: return Phrase.Written(wording(element, ref))
        return Phrase.Listed(textId(source) ?: return null)
    }

    /** A message, which stands in an attribute. */
    fun message(text: String): Phrase =
        textId(text)?.let { Phrase.Listed(it) } ?: Phrase.Written(Wording(listOf(Piece.Words(text))))

    fun wording(element: Element, ref: String): Wording {
        val pieces = ArrayList<Piece>()
        val words = StringBuilder()

        fun addWords() {
            if (words.isNotEmpty()) pieces.add(Piece.Words(words.toString()))
            words.setLength(0)
        }

        fun visit(parent: Element) {
            for (i in 0 until parent.childCount) {
                if (parent.getType(i) == Node.TEXT) words.append(parent.getText(i))
                if (parent.getType(i) != Node.ELEMENT) continue
                val child = parent.getElement(i)
                if (child.name == "output") {
                    addWords()
                    pieces.add(shown(child, ref) ?: continue)
                } else {
                    tagged(child, words) { visit(child) }
                }
            }
        }
        visit(element)
        addWords()
        return Wording(pieces)
    }

    private fun shown(output: Element, ref: String): Piece? {
        val rule = output.setting("value") ?: output.setting("ref") ?: return null
        return Piece.Shown(rules.read(rule, ref, RuleKind.SHOWN))
    }

    /** `<h:span style="…">` is the same as the tag written as text, which nearly all forms do. */
    private fun tagged(child: Element, words: StringBuilder, inside: () -> Unit) {
        if (child.namespace != HTML) return inside()
        words.append('<').append(child.name)
        child.attribute("style")?.let { words.append(" style=\"").append(it.replace("\"", "'")).append('"') }
        words.append('>')
        inside()
        words.append("</").append(child.name).append('>')
    }

    fun translations(form: FormParts, languages: List<Language>): Translations {
        val elements = form.model.first("itext")?.elementsNamed("translation").orEmpty()
        val byLanguage = elements.associate { translation ->
            val texts = translation.elementsNamed("text").associate { it.attribute("id").orEmpty() to formsOf(it) }
            translation.attribute("lang").orEmpty() to texts
        }
        return Translations(byLanguage, languages)
    }

    private fun formsOf(text: Element): TextForms {
        val id = text.attribute("id").orEmpty()
        // Forms name a text after its field: `/data/hh/name:label`.
        val ref = if (id.startsWith('/')) XPath.withoutPrefixes(id.substringBeforeLast(':')) else ""
        val byForm = text.elementsNamed("value").associateBy { it.attribute("form") }

        fun file(form: String) = byForm[form]?.words?.trim()?.ifEmpty { null }?.let(::fileName)
        val words = byForm[null] ?: byForm["long"] ?: byForm["short"]
        val media = if (byForm.keys.none { it in MEDIA }) {
            Media.NONE
        } else {
            Media(file("image"), file("big-image"), file("audio"), file("video"))
        }
        return TextForms(words?.let { wording(it, ref) }, byForm["guidance"]?.let { wording(it, ref) }, media)
    }

    companion object {
        private const val HTML = "http://www.w3.org/1999/xhtml"
        private val MEDIA = setOf("image", "big-image", "audio", "video")
        private val TEXT_ID = Regex("""^\s*jr:itext\(\s*(['"])(.*?)\1\s*\)\s*$""")

        fun textId(source: String): String? = TEXT_ID.find(source)?.groupValues?.get(2)
    }
}
