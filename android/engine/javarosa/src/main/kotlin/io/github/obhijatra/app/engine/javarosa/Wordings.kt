// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.Media
import io.github.obhijatra.app.engine.api.Text
import org.javarosa.core.model.instance.TreeReference

/** Says the texts of the form in the language that is in use, with the values in them as they are now. */
internal class Wordings(private val model: FormModel) {
    private val translations = model.form.translations

    /** The form's name for the language; empty when it has none. */
    var language: String = model.form.languages.firstOrNull { it.isDefault }?.name.orEmpty()
        private set

    /** Texts without values in them, which are most, are read once. */
    private val read = HashMap<Wording, Text>()

    /** By name or language tag. */
    fun use(name: String): Boolean {
        val wanted = name.trim()
        val languages = model.form.languages
        val found = languages.firstOrNull { it.name.equals(wanted, ignoreCase = true) }
            ?: languages.firstOrNull { it.tag.equals(wanted, ignoreCase = true) }
            ?: return false
        language = found.name
        return true
    }

    /** Null when there is nothing to say. */
    fun text(phrase: Phrase?, at: TreeReference): Text? = when (phrase) {
        null -> null
        is Phrase.Written -> text(phrase.wording, at)
        is Phrase.Listed -> translated(phrase.id, at)
    }

    fun translated(id: String, at: TreeReference): Text? = translations.find(id, language)?.words?.let { text(it, at) }

    /** Whether an answer stands in these words, so that they can be others at any moment. */
    fun showsAnswers(phrase: Phrase?): Boolean = when (phrase) {
        null -> false
        is Phrase.Written -> phrase.wording.fixed == null
        is Phrase.Listed -> showsAnswers(phrase.id)
    }

    fun showsAnswers(id: String): Boolean = translations.find(id, language)?.words?.let { it.fixed == null } ?: false

    fun guidance(phrase: Phrase?, at: TreeReference): Text? =
        (phrase as? Phrase.Listed)?.let { translations.find(it.id, language)?.guidance }?.let { text(it, at) }

    fun media(phrase: Phrase?): Media = if (phrase is Phrase.Listed) media(phrase.id) else Media.NONE

    fun media(id: String): Media = translations.find(id, language)?.media ?: Media.NONE

    private fun text(wording: Wording, at: TreeReference): Text? {
        if (wording.fixed?.trim() == NOT_TRANSLATED) return null
        val text = if (wording.fixed != null) {
            read.getOrPut(wording) { Markdown.text(listOf(Markdown.Part(wording.fixed, isValue = false))) }
        } else {
            Markdown.text(
                wording.pieces.map { piece ->
                    when (piece) {
                        is Piece.Words -> Markdown.Part(piece.text, isValue = false)
                        is Piece.Shown -> Markdown.Part(model.value(piece.rule, at).toString(), isValue = true)
                    }
                }
            )
        }
        return text.takeIf { it.nodes.isNotEmpty() }
    }

    private companion object {
        /** What pyxform writes where a translation is missing. */
        const val NOT_TRANSLATED = "-"
    }
}
