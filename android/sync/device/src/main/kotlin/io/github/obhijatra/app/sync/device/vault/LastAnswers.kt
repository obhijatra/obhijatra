// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.DeviceError.Code.NOT_FOUND
import io.github.obhijatra.app.sync.device.phone.Writer
import kotlinx.serialization.Serializable
import kotlinx.serialization.SerializationException

/**
 * The answers of the record of each form that was finished last here, for forms that begin the next one with them.
 *
 * Nobody may learn them from that next record who could not read them in their own. A server that somebody has taken
 * over could put another form in the place of this one, and have it hand them on in a field that no screen shows. So
 * it is noted what the form was called and who could open the record.
 */
class LastAnswers internal constructor(
    private val c: VaultContext,
    private val records: Records,
    private val library: Library
) {
    /**
     * Keeps those of a finished record. Only for a form that begins with them: they stay when the record itself is
     * deleted because it has been sent.
     */
    suspend fun keep(record: String) = c.off {
        val (answers, summary) = records.open(record)
        val row = records.row(record) ?: throw DeviceError(NOT_FOUND)
        val form = records.head(row).form ?: records.formOf(record).formName
        val keys = if (row.mode == SEALED) emptyList() else records.sealing(record)?.keys.orEmpty()
        val last = Last(answers.xml, form, row.mode, keys)
        library.setSetting(nameOf(summary.form), rowJson.encodeToString(Last.serializer(), last))
    }

    suspend fun forget(form: String) = library.dropSetting(nameOf(form))

    /** What a new record of this form may begin with, or null. */
    suspend fun of(form: FormSummary): String? = c.off {
        library.setting(nameOf(form.id))?.let(::read)
            ?.takeIf { it.form == form.item.formName && it.mayBeReadBy(form.sealing) }
            ?.xml
    }

    private fun read(text: String): Last? = try {
        rowJson.decodeFromString(Last.serializer(), text)
    } catch (_: SerializationException) {
        // From a version of the app that did not note yet who could open the record.
        null
    }

    /** True if nobody can open the next record who could not open this one. */
    private fun Last.mayBeReadBy(next: Sealing): Boolean =
        mode == SEALED || (next.mode == E2EE && next.keys.isNotEmpty() && keys.containsAll(next.keys))

    @Serializable
    private class Last(
        val xml: String,
        val form: FormName,
        val mode: String,
        /** Fingerprints; empty when the server could open the record. */
        val keys: List<String>
    )

    internal companion object {
        private const val PREFIX = "last|"

        private fun nameOf(form: String) = PREFIX + form

        /** Forgets those of forms that are not here any more: nobody can begin another record of them. */
        fun forgetOthers(tx: Writer, forms: Set<String>) {
            for (name in tx.query("SELECT name FROM settings WHERE name LIKE ?", "$PREFIX%") { it.text(0) }) {
                if (name.removePrefix(PREFIX) !in forms) Tables.settings.delete(tx, name)
            }
        }
    }
}
