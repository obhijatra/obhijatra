// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import groovy.json.JsonOutput
import org.gradle.api.DefaultTask
import org.gradle.api.GradleException
import org.gradle.api.file.RegularFileProperty
import org.gradle.api.provider.ListProperty
import org.gradle.api.tasks.Input
import org.gradle.api.tasks.OutputFile
import org.gradle.api.tasks.TaskAction

/** Writes the list of libraries inside the app, grouped by classpath, for the licence gate. */
abstract class RuntimeComponentsTask : DefaultTask() {
    @get:Input
    abstract val entries: ListProperty<String>

    @get:OutputFile
    abstract val report: RegularFileProperty

    @TaskAction
    fun write() {
        val byConfiguration = entries.get()
            .groupBy({ it.substringBefore(' ') }, { it.substringAfter(' ') })
            .toSortedMap()
            .mapValues { (_, coordinates) -> coordinates.distinct().sorted() }
        val document = mapOf("schema" to "obhijatra-runtime-components/1", "configurations" to byConfiguration)
        val file = report.get().asFile
        file.parentFile.mkdirs()
        file.writeText(JsonOutput.prettyPrint(JsonOutput.toJson(document)) + "\n")
        logger.lifecycle("Runtime components: ${byConfiguration.values.sumOf { it.size }} entries written to $file")
    }
}

/** Fails the build if a banned Google library is on the app's runtime classpath. */
abstract class GoogleFreeGateTask : DefaultTask() {
    @get:Input
    abstract val entries: ListProperty<String>

    @get:OutputFile
    abstract val report: RegularFileProperty

    @TaskAction
    fun check() {
        val all = entries.get()
        val bad = GoogleFree.violations(all)
        if (bad.isNotEmpty()) {
            throw GradleException(
                "Google-free gate FAILED: these libraries are not allowed inside Obhijatra " +
                    "(CLAUDE.md, ADR-18):\n" + bad.joinToString("\n") { "  - $it" },
            )
        }
        val file = report.get().asFile
        file.parentFile.mkdirs()
        file.writeText("Google-free gate passed: ${all.size} entries checked, none from a banned group.\n")
        logger.lifecycle("Google-free gate passed: ${all.size} entries checked.")
    }
}
