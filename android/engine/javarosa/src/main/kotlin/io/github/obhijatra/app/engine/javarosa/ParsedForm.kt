// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.AuditSettings
import io.github.obhijatra.app.engine.api.FormStyle
import io.github.obhijatra.app.engine.api.Language
import io.github.obhijatra.app.engine.api.RecordAudio
import org.javarosa.core.model.instance.FormInstance

/** A form as this module knows it, read once and shared by all its sessions. */
internal class ParsedForm(
    val id: String,
    val version: String,
    val title: String,
    val rootName: String,
    val languages: List<Language>,
    val style: FormStyle,
    val audit: AuditSettings?,
    val recordAudio: RecordAudio?,
    val encryptionKey: String?,
    val layout: List<LayoutItem>,
    val translations: Translations,
    val rules: List<BoundRule>,
    val checks: Map<String, Check>,
    val actions: List<FormAction>,
    val preloads: List<Preload>,
    val fields: Map<String, FieldType>,
    val alwaysRequired: Set<String>,
    val repeats: Set<String>,
    val lists: List<FormInstance>,
    val lastSavedLists: Set<String>,
    val watch: RuleWatch,
    val names: RecordNames,
    val skeleton: Skeleton
) {
    /** Where a record says which one it is. */
    val instanceId: String get() = "/$rootName/meta/instanceID"

    /** What the form writes by itself at this moment into the part of the record at [place], in this order. */
    fun actionsAt(moment: Moment, place: String): List<FormAction> =
        actions.filter { moment in it.moments && "${it.ref}/".startsWith("$place/") }

    /** The repeats whose number of entries follows an answer. */
    val countedRepeats: List<String> =
        layout.all().filterIsInstance<RepeatItem>().filter { it.count != null }.map { it.ref }.toList()

    /** The questions and notes by their place. */
    val questions: Map<String, QuestionItem> =
        layout.all().filterIsInstance<QuestionItem>().associateBy { it.ref }
}

/** A rule that the form engine keeps up to date for the field at [ref]. */
internal class BoundRule(val ref: String, val rule: GuardedRule)

/** What an answer must fulfil, and the form's words for when it does not. */
internal class Check(val constraint: GuardedRule?, val constraintMessage: Phrase?, val requiredMessage: Phrase?)

internal class FieldType(val name: String) {
    val code: Int = RuleReader.dataType(name)
    val isFile: Boolean get() = name == "binary"
}
