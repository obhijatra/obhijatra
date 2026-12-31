// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.api

/** Everything needed to go on with a record later. */
data class Draft(
    /**
     * All answers, also those hidden at the moment, and the entries that a smaller number took out. Only for opening
     * here again; never send it.
     */
    val xml: String,
    /** Path of the page the person was on; null at the end of the form. */
    val at: String? = "",
    val language: String? = null,
    /** Every file that [xml] names and this phone has: none of them may be deleted. */
    val files: List<AnswerFile> = emptyList()
) {
    /** Without the answers, which must not end up in a log. */
    override fun toString(): String = "Draft(${xml.length} characters, ${files.size} files)"
}

data class SavedRecord(val xml: String, val files: List<AnswerFile> = emptyList()) {
    override fun toString(): String = "SavedRecord(${xml.length} characters, ${files.size} files)"
}

/** A record that is ready to be sent. */
data class FinishedRecord(
    /** Exactly what is to be sent. */
    val xml: String,
    val instanceId: String,
    val instanceName: String?,
    val files: List<AnswerFile>,
    /** Names in the record whose files this phone does not have. */
    val missingFiles: List<String>,
    /** Rules of the form that could not be worked out. The record can still be sent; tell the form's owner. */
    val errors: List<CalculationError>
) {
    override fun toString(): String = "FinishedRecord(${xml.length} characters, ${files.size} files)"
}

/** [reason] is what the engine said, for the form's owner. */
data class CalculationError(val path: String, val reason: String)

sealed interface FinaliseResult {
    data class Ready(val record: FinishedRecord) : FinaliseResult

    /** The problems are shown from now on, wherever the person goes. */
    data class Problems(val problems: List<FieldProblem>) : FinaliseResult
}
