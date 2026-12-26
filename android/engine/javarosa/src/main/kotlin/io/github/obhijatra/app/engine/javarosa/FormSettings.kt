// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.AuditSettings
import io.github.obhijatra.app.engine.api.FormStyle
import io.github.obhijatra.app.engine.api.Language
import io.github.obhijatra.app.engine.api.RecordAudio

/** What a form says about itself as a whole. The form engine has no use for it, but the app does. */
internal object FormSettings {
    private val TAG = Regex("""\(([A-Za-z]{2,8}(?:-[A-Za-z0-9]{1,8})*)\)\s*$""")

    fun languages(form: FormParts): List<Language> {
        val translations = form.model.first("itext")?.elementsNamed("translation").orEmpty()
        val byDefault = translations.indexOfFirst { it.attribute("default") != null }.coerceAtLeast(0)
        return translations.mapIndexed { i, translation ->
            val name = translation.attribute("lang").orEmpty()
            Language(name, TAG.find(name)?.groupValues?.get(1), i == byDefault)
        }
    }

    fun style(form: FormParts): FormStyle {
        val words = form.body.attribute("class").orEmpty().split(' ')
        return FormStyle(pages = "pages" in words, grid = words.any { it.startsWith("theme-grid") })
    }

    fun audit(form: FormParts): AuditSettings? {
        val ref = "/${form.root.name}/meta/audit"
        if (!form.has(ref)) return null
        val bind = form.bindOf(ref)

        fun setting(name: String) = bind.setting(name, ODK)
        return AuditSettings(
            field = Places.field(ref),
            locationPriority = setting("location-priority"),
            locationMinInterval = setting("location-min-interval")?.toDoubleOrNull(),
            locationMaxAge = setting("location-max-age")?.toDoubleOrNull(),
            trackChanges = setting("track-changes") == "true",
            identifyUser = setting("identify-user") == "true",
            trackChangesReasons = setting("track-changes-reasons")
        )
    }

    fun recordAudio(form: FormParts): RecordAudio? {
        val action = form.model.everythingInside().firstOrNull { it.name == "recordaudio" && it.namespace == ODK }
        val ref = action?.let(FormParts::refOf) ?: return null
        return RecordAudio(Places.field(ref), action.setting("quality", ODK))
    }

    fun encryptionKey(form: FormParts): String? = form.model.first("submission")?.setting("base64RsaPublicKey")

    fun usesLastSaved(form: FormParts): Boolean = form.model.elementsNamed("instance").any(ListSource::isLastSaved)
}
