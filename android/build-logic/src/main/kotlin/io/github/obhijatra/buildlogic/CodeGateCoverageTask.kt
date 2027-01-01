// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import org.gradle.api.DefaultTask
import org.gradle.api.GradleException
import org.gradle.api.file.RegularFileProperty
import org.gradle.api.provider.ListProperty
import org.gradle.api.provider.Property
import org.gradle.api.tasks.Input
import org.gradle.api.tasks.OutputFile
import org.gradle.api.tasks.TaskAction
import org.gradle.work.DisableCachingByDefault

/**
 * `forbiddenApiGate` of a project, and `manifestRules` of an app: waits for the check of every variant, and fails with
 * OBHIJATRA_GATE_COVERAGE if a variant that has to be there has none. So a check that was never connected cannot pass
 * in silence.
 */
@DisableCachingByDefault(because = "it only compares two short lists")
abstract class CodeGateCoverageTask : DefaultTask() {
    @get:Input
    abstract val gateName: Property<String>

    @get:Input
    abstract val projectPath: Property<String>

    /** The variants or source sets that have to be checked. */
    @get:Input
    abstract val required: ListProperty<String>

    /** Those that have a check. */
    @get:Input
    abstract val wired: ListProperty<String>

    @get:Input
    abstract val problems: ListProperty<String>

    @get:OutputFile
    abstract val report: RegularFileProperty

    @TaskAction
    fun verify() {
        val checked = wired.get()
        val gaps = problems.get() + (required.get() - checked.toSet()).map { "$it was not checked" }
        val failure = Gates.failure(gateName.get(), projectPath.get(), gaps, emptyList())
        writeReport(report, "${gateName.get()} ${verdict(failure)} in ${projectPath.get()}", failure) {
            appendLine("Checked: ${checked.joinToString().ifEmpty { "nothing" }}")
            gaps(gaps)
        }
    }
}

/** The word in the first line of every report, which CI looks for. */
internal fun verdict(failure: String?): String = if (failure == null) "passed" else "FAILED"

internal fun StringBuilder.gaps(gaps: List<String>) {
    if (gaps.isEmpty()) return
    appendLine("Not everything could be checked (${Coverage.CODE}):")
    gaps.forEach { appendLine("  * $it") }
}

/** Writes the report first, so that it is there to read after a failure too. */
internal fun DefaultTask.writeReport(
    report: RegularFileProperty,
    firstLine: String,
    failure: String?,
    more: StringBuilder.() -> Unit
) {
    val file = report.get().asFile
    file.parentFile.mkdirs()
    file.writeText(buildString { appendLine(firstLine).more() })
    logger.lifecycle(firstLine)
    failure?.let { throw GradleException(it) }
}
