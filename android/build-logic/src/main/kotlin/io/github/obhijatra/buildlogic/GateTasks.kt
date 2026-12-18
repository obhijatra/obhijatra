// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import groovy.json.JsonOutput
import org.gradle.api.DefaultTask
import org.gradle.api.GradleException
import org.gradle.api.file.RegularFileProperty
import org.gradle.api.provider.ListProperty
import org.gradle.api.provider.Property
import org.gradle.api.tasks.Input
import org.gradle.api.tasks.Optional
import org.gradle.api.tasks.OutputFile
import org.gradle.api.tasks.TaskAction

/**
 * Writes the list of libraries inside the app, grouped by classpath, for the licence gate: every shipped
 * runtime classpath (Classpaths.ships) and the desugaring library, empty ones included.
 */
abstract class RuntimeComponentsTask : DefaultTask() {
    @get:Input
    abstract val facts: ListProperty<String>

    @get:Input
    abstract val requiredClasspaths: ListProperty<String>

    @get:Input
    abstract val coverageProblems: ListProperty<String>

    @get:OutputFile
    abstract val report: RegularFileProperty

    @TaskAction
    fun write() {
        val parsed = Facts.parse(facts.get())
        val gaps = Coverage.gaps(requiredClasspaths.get(), coverageProblems.get(), parsed)
        Gates.failure(name, path, gaps, emptyList())?.let { throw GradleException(it) }
        val byConfiguration = parsed.inspected.distinct().filter(Classpaths::ships)
            .associateWith { classpath ->
                parsed.components.filter { it.configuration == classpath }.map { it.coordinate }.distinct().sorted()
            }
            .toSortedMap()
        val document = mapOf("schema" to "obhijatra-runtime-components/1", "configurations" to byConfiguration)
        val file = report.get().asFile
        file.parentFile.mkdirs()
        file.writeText(JsonOutput.prettyPrint(JsonOutput.toJson(document)) + "\n")
        logger.lifecycle("Runtime components: ${byConfiguration.values.sumOf { it.size }} entries written to $file")
    }
}

/** Runs one supply-chain gate (see Gates) over one project's resolved classpaths. */
abstract class SupplyChainGateTask : DefaultTask() {
    @get:Input
    abstract val gate: Property<String>

    @get:Input
    abstract val projectPath: Property<String>

    @get:Input
    abstract val facts: ListProperty<String>

    @get:Input
    abstract val requiredClasspaths: ListProperty<String>

    @get:Input
    abstract val coverageProblems: ListProperty<String>

    /** -Pobhijatra.javarosa, when given. */
    @get:Input
    @get:Optional
    abstract val askedJavaRosa: Property<String>

    /** The version catalogue's allowed JavaRosa versions, the default first. */
    @get:Input
    abstract val allowedJavaRosa: ListProperty<String>

    @get:OutputFile
    abstract val report: RegularFileProperty

    @TaskAction
    fun run() {
        val parsed = Facts.parse(facts.get())
        val gaps = Coverage.gaps(requiredClasspaths.get(), coverageProblems.get(), parsed)
        val findings =
            Gates.findings(gate.get(), projectPath.get(), parsed, askedJavaRosa.orNull, allowedJavaRosa.get())
        Gates.failure(gate.get(), projectPath.get(), gaps, findings)?.let { throw GradleException(it) }
        val text = Gates.report(gate.get(), projectPath.get(), parsed)
        val file = report.get().asFile
        file.parentFile.mkdirs()
        file.writeText(text)
        logger.lifecycle(text.lineSequence().first())
    }
}
