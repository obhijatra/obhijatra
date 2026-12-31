// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.fill

import io.github.obhijatra.app.sync.device.vault.RecordSummary
import io.github.obhijatra.app.sync.device.vault.Vault
import org.json.JSONException
import org.json.JSONObject

/** What somebody finds in a place where a form was opened. */
internal sealed interface Found {
    data class ToFillIn(val task: Task) : Found

    /** @property record null once the server has it and no copy is kept on this phone. */
    data class Finished(val form: String, val isCorrection: Boolean, val record: RecordSummary?) : Found
}

/**
 * Remembers which record belongs to the place in the app where a form is open. That place does not change when the
 * first answer makes a draft of a new record. After a lock, or after Android has ended the app, the person must find
 * what they had begun or finished there, and not an empty form.
 *
 * It is noted before the draft is made, so that there is no moment at which a draft exists and nobody knows about it.
 *
 * @param mark names the place, see [FillHolder].
 */
internal class Visits(private val vault: Vault, private val mark: String) {
    /** Another record of the same form is begun in this place. */
    suspend fun again(form: String) = note(form, "")

    /** A draft with this instance ID is about to be made. */
    suspend fun begins(instance: String) = note(read()?.optString(FORM).orEmpty(), instance)

    /**
     * The record of this place is finished. That can be seen from the record itself, but only for as long as there is
     * a copy of it here. Nothing of its answers is noted, because of some forms none may stay.
     */
    suspend fun ends(form: String, instance: String, isCorrection: Boolean) =
        note(form, instance, if (isCorrection) CORRECTION else RECORD)

    /** What was begun here before, or else what is [asked] for. */
    suspend fun now(asked: Task): Found {
        val note = read()
        val form = note?.optString(FORM).orEmpty()
        val end = note?.optString(END).orEmpty()
        val begun = note?.optString(INSTANCE).orEmpty().ifEmpty { null }?.let { recordOf(it) }
        val task = when {
            begun != null -> Task.Draft(begun.id)

            // A finished record leaves this phone only once the server has it.
            end.isNotEmpty() -> return Found.Finished(form, end == CORRECTION, null)

            form.isNotEmpty() -> Task.New(form)

            else -> asked
        }
        val record = begun ?: (task as? Task.Draft)?.let { vault.records.summary(it.record) }
        if (record == null || record.state == RecordSummary.State.DRAFT) return Found.ToFillIn(task)
        return Found.Finished(record.form, record.replaces.isNotEmpty(), record)
    }

    private suspend fun recordOf(instance: String): RecordSummary? =
        vault.records.list(*RecordSummary.State.entries.toTypedArray()).find { it.instance == instance }

    private suspend fun read(): JSONObject? = try {
        vault.library.setting(OPEN)?.let(::JSONObject)?.takeIf { it.optString(MARK) == mark }
    } catch (_: JSONException) {
        null
    }

    private suspend fun note(form: String, instance: String, end: String = "") {
        val note = JSONObject().put(MARK, mark).put(FORM, form).put(INSTANCE, instance).put(END, end)
        vault.library.setSetting(OPEN, note.toString())
    }

    private companion object {
        const val OPEN = "open-form"
        const val MARK = "mark"
        const val FORM = "form"
        const val INSTANCE = "instance"

        /** What has come to its end here; "" as long as nothing has. */
        const val END = "end"
        const val RECORD = "record"
        const val CORRECTION = "correction"
    }
}
