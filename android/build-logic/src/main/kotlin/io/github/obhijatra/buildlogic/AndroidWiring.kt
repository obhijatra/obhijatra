// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import com.android.build.api.artifact.ScopedArtifact
import com.android.build.api.artifact.SingleArtifact
import com.android.build.api.dsl.ApplicationExtension
import com.android.build.api.variant.AndroidComponentsExtension
import com.android.build.api.variant.ApplicationAndroidComponentsExtension
import com.android.build.api.variant.LibraryAndroidComponentsExtension
import com.android.build.api.variant.ScopedArtifacts
import com.android.build.api.variant.Variant
import java.util.concurrent.Callable
import org.gradle.api.GradleException
import org.gradle.api.Project
import org.gradle.api.tasks.SourceSet

/**
 * Connects the code gates with the build variants of Android modules. Only this file uses the interface of the Android
 * Gradle Plugin. A new build type is found by itself.
 */
internal object AndroidWiring {
    fun application(inputs: CodeGateInputs) {
        val project = inputs.project
        val types = extension<ApplicationExtension>(project).buildTypes
        extension<ApplicationAndroidComponentsExtension>(project).everyVariant(project) { variant ->
            val scan = scan(inputs, variant)
            val type = variant.buildType.orEmpty()
            val rules = project.tasks.register(
                "${CodeGates.MANIFEST_RULES}${CodeGates.cap(variant.name)}",
                ManifestRulesTask::class.java
            ) {
                group = "verification"
                description = "Holds the merged manifest of ${variant.name} against the manifest rules."
                mergedManifest.set(variant.artifacts.get(SingleArtifact.MERGED_MANIFEST))
                lists.from(inputs.lists)
                module.set(inputs.module)
                buildType.set(type)
                buildTypes.set(types.names.toList())
                namespace.set(variant.namespace)
                applicationId.set(variant.applicationId)
                debuggable.set(variant.debuggable)
                aaptParameters.set(variant.androidResources.aaptAdditionalParameters)
                problems.set(inputs.problems)
                val file = "${CodeGates.REPORTS}/manifest-rules-${variant.name}.txt"
                report.set(project.layout.buildDirectory.file(file))
            }
            inputs.manifestChecked += variant.name

            val fallbacks = types.findByName(type)?.matchingFallbacks.orEmpty()
            val others = Callable { CodeGates.scansOfOthers(project, listOf(type) + fallbacks) }
            // Before the app is installed, also by Android Studio, and before anything is packed. What signs or
            // splits an app afterwards reads what these have written.
            variant.lifecycleTasks.registerPreInstallation(scan, rules, others)
            val name = CodeGates.cap(variant.name)
            val packing = setOf("assemble$name", "bundle$name", "package$name", "package${name}Bundle")
            CodeGates.hook(project, packing, listOf(scan, rules, others))
        }
    }

    fun library(inputs: CodeGateInputs) {
        val project = inputs.project
        extension<LibraryAndroidComponentsExtension>(project).everyVariant(project) { variant ->
            CodeGates.hook(project, setOf("assemble${CodeGates.cap(variant.name)}"), scan(inputs, variant))
        }
    }

    /** The scan of what the module itself compiles for this variant: Kotlin, Java and what the build has written. */
    private fun scan(inputs: CodeGateInputs, variant: Variant) = inputs.scan(variant.name, readsMain = true) {
        // Every variant compiles src/main.
        expectClasses.set(inputs.hasCode(SourceSet.MAIN_SOURCE_SET_NAME))
    }.also { task ->
        variant.artifacts.forScope(ScopedArtifacts.Scope.PROJECT).use(task)
            .toGet(ScopedArtifact.CLASSES, ForbiddenApiTask::jars, ForbiddenApiTask::dirs)
        for (sources in listOfNotNull(variant.sources.java, variant.sources.kotlin)) {
            // Without what tasks write while the build runs: there is nothing yet to ask for. That lies in the
            // build folder, and the tasks in the module's own build file.
            inputs.sourceFolders += sources.static.map { all -> all.map { it.asFile } }
        }
    }

    /** [block] runs later, when CodeGates.guarded around this has long returned, so it has its own. */
    private fun <V : Variant> AndroidComponentsExtension<*, *, V>.everyVariant(project: Project, block: (V) -> Unit) =
        onVariants(selector().all()) { variant -> CodeGates.guarded(project) { block(variant) } }

    private inline fun <reified T : Any> extension(project: Project): T =
        project.extensions.findByType(T::class.java) ?: throw GradleException(
            "${Coverage.CODE}: ${project.path} is an Android module, but has no ${T::class.java.simpleName}. The " +
                "Android plugins have to be named in the plugins block of the root build file (apply false), beside " +
                "obhijatra.gates."
        )
}
