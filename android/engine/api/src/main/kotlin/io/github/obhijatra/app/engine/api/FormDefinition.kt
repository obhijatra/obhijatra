// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.api

/** A form that has been read and can be filled in. Several sessions may be open at the same time. */
interface FormDefinition {
    val id: String

    /** Empty when the form has none. */
    val version: String
    val title: String

    /** Empty when the form has only one, which it does not name. */
    val languages: List<Language>

    /** The form's `style` setting. */
    val style: FormStyle
    val audit: AuditSettings?
    val recordAudio: RecordAudio?

    /** The form's own ODK encryption key. Nothing here uses it. */
    val encryptionKey: String?

    /** Whether the form takes the place without asking a question. */
    val usesLocation: Boolean
    val usesLastSaved: Boolean

    /** Every question of the form once, in its order: to see beforehand whether this phone can ask all of them. */
    val questions: List<AskedQuestion>

    /** The record that `last-saved` refers to, for sessions opened from now on. */
    suspend fun setLastSaved(xml: String?)

    /**
     * Opens a record: new, from a draft, to change or to look at. Close it when done.
     *
     * @throws FormException when the record is damaged or belongs to another form.
     */
    suspend fun open(options: SessionOptions = SessionOptions()): FormSession
}

data class Language(
    /** The name to pass to [FormSession.setLanguage]. */
    val name: String,
    /** Its language tag (`bn`), when the form gives one: `বাংলা (bn)`. */
    val tag: String?,
    val isDefault: Boolean
)

data class FormStyle(val pages: Boolean, val grid: Boolean)

/** ODK's audit settings for the form, for the app that keeps the log. */
data class AuditSettings(
    val field: String,
    val locationPriority: String?,
    val locationMinInterval: Double?,
    val locationMaxAge: Double?,
    val trackChanges: Boolean,
    val identifyUser: Boolean,
    val trackChangesReasons: String?
)

/** Field and quality for sound recorded while the form is open. */
data class RecordAudio(val field: String, val quality: String?)

/** What is known of a question before the form is opened. */
data class AskedQuestion(
    val field: String,
    val type: QuestionType,
    val appearance: Appearance,
    /** The form always insists on an answer, whatever the other answers are. */
    val alwaysRequired: Boolean
)
