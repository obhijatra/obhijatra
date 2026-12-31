// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.atomic.AtomicBoolean

/**
 * A version of a form that somebody has open, until they close it. Before the first answer there is no record that
 * needs the version, and it would go as soon as a newer one is here. So it stays for as long as it is open, and with
 * it the sent record that they are about to correct, if they opened one.
 */
class OpenForm internal constructor(
    val version: String,
    /** What the form was called when a new record of it was begun; null for a correction. See [Head.form]. */
    internal val form: FormName?,
    private val letGo: () -> Unit
) : AutoCloseable {
    private val isClosed = AtomicBoolean()
    internal val isOpen: Boolean get() = !isClosed.get()

    /** Closed twice, it must not let go of somebody else's. */
    override fun close() {
        if (!isClosed.getAndSet(true)) letGo()
    }
}

/** A form to begin a record with. */
data class FormToFill(
    val form: FormSummary,
    /** The version to fill in, held until it is closed. Null while there is none; see [FormSummary.ready]. */
    val open: OpenForm?
)

/** The versions of forms that are open now. In memory only: an app that starts again reads its form anew. */
internal class OpenForms {
    /** How many have each of them open, by version and by the record that is to be corrected. */
    private val versions = ConcurrentHashMap<String, Int>()
    private val records = ConcurrentHashMap<String, Int>()

    /** Opens a version for a new record of [form], or to correct [record]. */
    fun open(version: String, form: FormName? = null, record: String? = null): OpenForm {
        versions.add(version)
        record?.let { records.add(it) }
        return OpenForm(version, form) {
            versions.letGo(version)
            record?.let { records.letGo(it) }
        }
    }

    fun isOpen(version: String): Boolean = versions.containsKey(version)

    fun isBeingCorrected(record: String): Boolean = records.containsKey(record)

    private fun ConcurrentHashMap<String, Int>.add(id: String) = merge(id, 1, Int::plus)

    private fun ConcurrentHashMap<String, Int>.letGo(id: String) =
        computeIfPresent(id) { _, n -> (n - 1).takeIf { it > 0 } }
}
