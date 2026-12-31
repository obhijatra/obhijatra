// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.fill

import io.github.obhijatra.app.engine.api.AnswerFile
import io.github.obhijatra.app.engine.api.Draft
import io.github.obhijatra.app.engine.api.SavedRecord
import io.github.obhijatra.app.engine.api.SessionEvent
import io.github.obhijatra.app.engine.api.SessionMode
import io.github.obhijatra.app.engine.api.SessionOptions
import io.github.obhijatra.app.engine.api.UserDetails
import io.github.obhijatra.app.feature.formentry.ArrivedFile
import io.github.obhijatra.app.feature.work.FormName
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.SyncEngine
import io.github.obhijatra.app.sync.device.sync.AccountItem
import io.github.obhijatra.app.sync.device.sync.ItemKind
import io.github.obhijatra.app.sync.device.vault.FormSummary
import io.github.obhijatra.app.sync.device.vault.KeyQuestion
import io.github.obhijatra.app.sync.device.vault.OpenForm
import io.github.obhijatra.app.sync.device.vault.RecordSummary
import io.github.obhijatra.app.sync.device.vault.Sealing

/** Everything that is known about a record before its form is opened. */
internal class Plan(
    val form: String,
    val version: String,
    /** As it is called in lists; null when the phone does not have the form any more. */
    val name: FormName?,
    /** The language may still be missing in it. */
    val options: SessionOptions,
    /** The draft, once there is one. */
    val record: String? = null,
    /** The finished record that is about to be corrected, as long as there is no draft of the correction. */
    val corrects: String? = null,
    val isCorrection: Boolean = false,
    /** What the office wrote about the record that is corrected, or "". */
    val request: String = "",
    /** What the record has been called in lists, or "". */
    val title: String = "",
    /** Not even the server can read this record. */
    val isSealed: Boolean,
    /** The office wants that people send the records of this form themselves. */
    val isByHand: Boolean,
    /** A photo that was stored just before the app ended. */
    val arrived: ArrivedFile? = null,
    /** While there is no draft: the form is kept for this record. */
    val begun: OpenForm? = null,
    /** For a new record: what the last one said, as some forms begin with that. */
    val last: String? = null
) {
    /** Nothing of this record exists yet. */
    val isNew: Boolean get() = record == null && corrects == null
}

/**
 * Finds out whether something can be filled in now, and what the form gets to know. Throws a [DeviceError] if not.
 * What must stay as it is while the form is open goes into [held].
 */
internal class Planner(private val engine: SyncEngine, private val device: String?, private val held: Held) {
    private val vault = engine.vault

    suspend fun begin(task: Task): Plan = when (task) {
        is Task.New -> new(task.form)
        is Task.Draft -> draft(task.record)
        is Task.Correct -> correction(task.record)
    }

    /** In the order in which a person would want to know; the first reason counts. */
    private suspend fun new(form: String): Plan {
        val (now, open) = vault.library.begin(form) ?: throw DeviceError(DeviceError.Code.NOT_FOUND)
        val begun = open?.let(held::add) ?: throw DeviceError(DeviceError.Code.FORM_NOT_READY)
        if (now.item.state != "open") throw DeviceError(DeviceError.Code.FORM_CLOSED)
        if (vault.records.appTooOld()) throw DeviceError(DeviceError.Code.UPDATE_NEEDED)
        if (now.question == KeyQuestion.FIRST) throw DeviceError(DeviceError.Code.KEYS_NOT_ACCEPTED)
        return Plan(
            form,
            begun.version,
            now.called,
            options(SessionMode.NEW),
            isSealed = now.sealing.isSealed,
            isByHand = now.isByHand,
            begun = begun,
            last = vault.lastAnswers.of(now)
        )
    }

    /** The draft must be held: nobody else may write to it while it is read. */
    suspend fun draft(record: String): Plan {
        val (answers, summary) = vault.records.open(record)
        if (summary.state != RecordSummary.State.DRAFT) throw DeviceError(DeviceError.Code.NOT_A_DRAFT)
        val files = vault.answerFiles(record)
        val place = Place.of(answers.place)
        val mode = if (summary.replaces.isEmpty()) SessionMode.NEW else SessionMode.EDIT
        val draft = Draft(answers.xml, place.at, place.language, files)
        val form = vault.library.form(summary.form)
        return Plan(
            form = summary.form,
            version = summary.version,
            name = form?.called,
            options = options(mode).copy(draft = draft),
            record = record,
            isCorrection = mode == SessionMode.EDIT,
            request = originalOf(summary)?.note.orEmpty(),
            title = summary.title,
            isSealed = vault.records.sealing(record).isSealed,
            isByHand = form.isByHand,
            arrived = place.arriving?.let { arrived(it, files, answers.xml) }
        )
    }

    /** The correction of this record that was begun and is still a draft, or null. */
    suspend fun begun(record: String): String? {
        val by = vault.records.summary(record).correctedBy.ifEmpty { return null }
        return by.takeIf { vault.records.summary(it).state == RecordSummary.State.DRAFT }
    }

    private suspend fun correction(record: String): Plan {
        // First of all, so that its time cannot come while it is read.
        val begun = held.add(vault.records.toCorrect(record))
        val (answers, summary) = vault.records.open(record)
        if (!summary.mayCorrect) throw DeviceError(DeviceError.Code.EDIT_NOT_ALLOWED)
        val form = vault.library.form(summary.form)
        val saved = SavedRecord(answers.xml, vault.answerFiles(record))
        return Plan(
            form = summary.form,
            version = summary.version,
            name = form?.called,
            options = options(SessionMode.EDIT).copy(record = saved),
            corrects = record,
            isCorrection = true,
            request = summary.note,
            title = summary.title,
            isSealed = vault.records.sealing(record).isSealed,
            isByHand = form.isByHand,
            begun = begun
        )
    }

    /** The finished record that this draft corrects, if it is still on this phone. */
    private suspend fun originalOf(draft: RecordSummary): RecordSummary? {
        if (draft.replaces.isEmpty()) return null
        val finished = RecordSummary.State.entries - RecordSummary.State.DRAFT
        return vault.records.list(*finished.toTypedArray()).find { it.instance == draft.replaces }
    }

    /** The answers may name it already: then only the note about it is old. */
    private fun arrived(file: Arriving, files: List<AnswerFile>, xml: String): ArrivedFile? =
        files.find { it.name == file.name && ">${it.name}<" !in xml }?.let { ArrivedFile(file.question, it) }

    private suspend fun options(mode: SessionMode): SessionOptions {
        val me = vault.library.all(ItemKind.ACCOUNT).firstOrNull()
        val user = UserDetails(me?.name, me?.property("email"), me?.property("phone"))
        return SessionOptions(mode, user = user, device = device, onEvent = ::happened)
    }

    /** Whoever fills in a form is using the app, whatever the screen hears of it. */
    @Suppress("UNUSED_PARAMETER")
    private fun happened(event: SessionEvent) = engine.used()
}

private fun AccountItem.property(name: String): String? = properties[name]?.takeIf { it.isNotEmpty() }

internal val FormSummary.called: FormName get() = FormName(item.name, item.titles)
private val Sealing?.isSealed: Boolean get() = this?.mode == "e2ee"
internal val FormSummary?.isByHand: Boolean get() = this?.item?.settings?.autoSend == false
