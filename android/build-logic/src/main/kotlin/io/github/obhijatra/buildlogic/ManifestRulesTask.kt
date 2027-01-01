// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import org.gradle.api.DefaultTask
import org.gradle.api.file.ConfigurableFileCollection
import org.gradle.api.file.RegularFileProperty
import org.gradle.api.provider.ListProperty
import org.gradle.api.provider.Property
import org.gradle.api.tasks.CacheableTask
import org.gradle.api.tasks.Input
import org.gradle.api.tasks.InputFile
import org.gradle.api.tasks.InputFiles
import org.gradle.api.tasks.OutputFile
import org.gradle.api.tasks.PathSensitive
import org.gradle.api.tasks.PathSensitivity
import org.gradle.api.tasks.TaskAction

/**
 * Holds the merged manifest of one build variant of the app against ManifestRules (OBHIJATRA_MANIFEST_RULES). The
 * report has the rows that the manifest gives, ready to be copied into the lists in docs/security once a person has
 * looked at them. It is written before the task fails.
 */
@CacheableTask
abstract class ManifestRulesTask : DefaultTask() {
    @get:InputFile
    @get:PathSensitive(PathSensitivity.NONE)
    abstract val mergedManifest: RegularFileProperty

    /** The pages of ReviewedList. */
    @get:InputFiles
    @get:PathSensitive(PathSensitivity.NAME_ONLY)
    abstract val lists: ConfigurableFileCollection

    /** The module's folder from the top of the repository ("android/app"), or "" if nobody knows it. */
    @get:Input
    abstract val module: Property<String>

    @get:Input
    abstract val buildType: Property<String>

    /** Every build type that there is, so that a row for another one is found out. */
    @get:Input
    abstract val buildTypes: ListProperty<String>

    @get:Input
    abstract val namespace: Property<String>

    @get:Input
    abstract val applicationId: Property<String>

    @get:Input
    abstract val debuggable: Property<Boolean>

    @get:Input
    abstract val aaptParameters: ListProperty<String>

    /** Gaps that were found while the build was put together. */
    @get:Input
    abstract val problems: ListProperty<String>

    @get:OutputFile
    abstract val report: RegularFileProperty

    @TaskAction
    fun verify() {
        val gaps = problems.get().toMutableList()
        val found = mutableListOf<String>()
        val rows = ReviewedList.entries.associateWith { list ->
            val page = lists.files.singleOrNull { it.invariantSeparatorsPath.endsWith("/${list.path}") && it.isFile }
            if (page == null) gaps += "${list.path} is not there"
            try {
                page?.let { list.read(it.readText()) }.orEmpty()
            } catch (error: IllegalArgumentException) {
                found += "${list.path}, ${error.message}"
                emptyList()
            }
        }
        for ((list, all) in rows) {
            for (row in all) {
                val types = row.buildTypes.orEmpty() - buildTypes.get().toSet()
                if (row.module != module.get()) found += "${list.path}, line ${row.line}: there is no app ${row.module}"
                if (types.isNotEmpty()) found += "${list.path}, line ${row.line}: there is no build type $types"
            }
        }
        val variant = ManifestRules.Variant(
            module.get(),
            buildType.get(),
            namespace.get(),
            applicationId.get(),
            debuggable.get(),
            aaptParameters.get()
        )
        val result = ManifestRules.check(mergedManifest.get().asFile.readText(), rows, variant)
        found += result.problems

        val where = module.get()
        val title = "${ManifestRules.CODE}: the merged manifest of $where (${buildType.get()}) breaks these rules:"
        val failure = Gates.failure(name, where, gaps, listOf(title to found))
        writeReport(report, "$name ${verdict(failure)} in $where: build type ${buildType.get()}", failure) {
            appendLine("Problems (${found.size}):")
            found.forEach { appendLine("  - $it") }
            gaps(gaps)
            for ((list, keys) in result.found) {
                appendLine("For ${list.path}:")
                keys.sorted().forEach { appendLine("  " + list.paste(it, where, buildType.get())) }
            }
        }
    }
}
