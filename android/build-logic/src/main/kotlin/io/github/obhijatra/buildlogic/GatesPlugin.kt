// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import org.gradle.api.GradleException
import org.gradle.api.Plugin
import org.gradle.api.Project
import org.gradle.api.provider.Provider

/**
 * The Google-free gate (ADR-18; CLAUDE.md "Gates that must stay on").
 *
 * Plain English: the app must contain no Google Play services, Firebase, ML Kit or Material
 * Components code. Applied once, in the root build file, this plugin
 * - stops the build at once if any module applies a banned Gradle plugin (google-services,
 *   Crashlytics, oss-licenses and similar); and
 * - in the app module, adds two tasks: `runtimeComponents`, which lists every library that ships
 *   inside the app (for the licence gate), and `googleFreeGate`, which fails if any of them comes
 *   from a banned group. Both run before every build of the app and as part of `check`.
 */
class GatesPlugin : Plugin<Project> {
    override fun apply(target: Project) {
        if (target != target.rootProject) {
            throw GradleException("Apply the obhijatra.gates plugin in the root build file only.")
        }
        // The kotlin-dsl plugin gives Gradle's Action lambdas an implicit receiver (`this`).
        target.allprojects {
            val project = this
            GoogleFree.BANNED_PLUGIN_IDS.forEach { id ->
                project.pluginManager.withPlugin(id) {
                    throw GradleException(
                        "Google-free gate: ${project.path} applies the Gradle plugin '$id', which is not allowed " +
                            "(CLAUDE.md, ADR-18). Remove it.",
                    )
                }
            }
            project.pluginManager.withPlugin("com.android.application") {
                registerAppTasks(project)
            }
        }
    }

    private fun registerAppTasks(project: Project) {
        val entries: Provider<List<String>> = RUNTIME_CONFIGURATIONS
            .map { name -> entriesFor(project, name) }
            .reduce { left, right -> left.zip(right) { a, b -> a + b } }

        val components = project.tasks.register("runtimeComponents", RuntimeComponentsTask::class.java) {
            group = "verification"
            description = "Lists every library that ships inside the app (input for the licence gate)."
            this.entries.set(entries)
            report.set(project.layout.buildDirectory.file("reports/obhijatra/runtime-components.json"))
        }
        val gate = project.tasks.register("googleFreeGate", GoogleFreeGateTask::class.java) {
            group = "verification"
            description = "Fails if Google Play services, Firebase, ML Kit or Material Components reach the app."
            this.entries.set(entries)
            report.set(project.layout.buildDirectory.file("reports/obhijatra/google-free-gate.txt"))
        }
        project.tasks.named { it == "preBuild" || it == "check" }.configureEach {
            dependsOn(gate)
        }
        project.tasks.named { it == "check" }.configureEach {
            dependsOn(components)
        }
    }

    private fun entriesFor(project: Project, configurationName: String): Provider<List<String>> =
        project.provider { project.configurations.getByName(configurationName) }
            .flatMap { it.incoming.resolutionResult.rootComponent }
            .map { root -> GoogleFree.moduleIds(root).map { "$configurationName $it" } }

    companion object {
        /** The variant classpaths whose libraries end up inside the app. */
        val RUNTIME_CONFIGURATIONS = listOf("debugRuntimeClasspath", "releaseRuntimeClasspath")
    }
}
