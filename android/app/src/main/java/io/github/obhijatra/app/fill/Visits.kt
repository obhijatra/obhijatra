// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.fill

import io.github.obhijatra.app.sync.device.vault.RecordSummary
import io.github.obhijatra.app.sync.device.vault.Vault
import org.json.JSONException
import org.json.JSONObject

/**
 * Remembers which record belongs to the place in the app where a form is open. That place does not change when the
 * first answer makes a draft of a new record. After a lock, or after Android has ended the app, the person must find
 * what they had begun there, and not an empty form.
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

    /** What to open: what was begun here before, or else what is [asked] for. */
    suspend fun now(asked: Task): Task {
        val note = read() ?: return asked
        val instance = note.optString(INSTANCE)
        val form = note.optString(FORM)
        val record = if (instance.isEmpty()) null else recordOf(instance)
        return when {
            record != null -> Task.Draft(record.id)
            form.isNotEmpty() -> Task.New(form)
            else -> asked
        }
    }

    private suspend fun recordOf(instance: String): RecordSummary? =
        vault.records.list(*RecordSummary.State.entries.toTypedArray()).find { it.instance == instance }

    private suspend fun read(): JSONObject? = try {
        vault.library.setting(OPEN)?.let(::JSONObject)?.takeIf { it.optString(MARK) == mark }
    } catch (_: JSONException) {
        null
    }

    private suspend fun note(form: String, instance: String) {
        val note = JSONObject().put(MARK, mark).put(FORM, form).put(INSTANCE, instance)
        vault.library.setSetting(OPEN, note.toString())
    }

    private companion object {
        const val OPEN = "open-form"
        const val MARK = "mark"
        const val FORM = "form"
        const val INSTANCE = "instance"
    }
}
