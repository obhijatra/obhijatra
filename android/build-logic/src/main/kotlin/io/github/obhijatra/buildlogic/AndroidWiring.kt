// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import com.android.build.api.artifact.ScopedArtifact
import com.android.build.api.artifact.SingleArtifact
import com.android.build.api.variant.ApplicationAndroidComponentsExtension
import com.android.build.api.variant.HasTestFixtures
import com.android.build.api.variant.LibraryAndroidComponentsExtension
import com.android.build.api.variant.ScopedArtifacts
import com.android.build.api.variant.Variant
import org.gradle.api.GradleException
import org.gradle.api.Project
import org.gradle.api.tasks.SourceSet
import org.gradle.api.tasks.TaskProvider

/**
 * The code gates' Android wiring: the only file that uses the Android Gradle Plugin's API (AGP 9.5.3, compile
 * only; at run time the build's own Android Gradle Plugin supplies it, see CodeGates.guarded).
 *
 * Plain English: for every build variant of an Android app or library, the forbidden-API scan reads the variant's
 * own compiled classes (the project scope: Kotlin, Java, generated code, R and BuildConfig), and in apps the
 * manifest rules read the merged manifest. Building an APK (`assemble<V>`, `package<V>`), an app bundle
 * (`bundle<V>`, `package<V>Bundle`) or a library (`assemble<V>`, `bundle<V>Aar`), and installing (the
 * pre-installation hook, which `install<V>` and Android Studio's deploy run), first runs the variant's gates.
 *
 * Cost: an APK or app-bundle build also compiles and scans every other module of the build (today the two engine
 * modules), because it waits for every other project's `forbiddenApiGate`.
 */
internal object AndroidWiring {
    fun application(inputs: CodeGateInputs) {
        val project = inputs.project
        val components = project.extensions.findByType(ApplicationAndroidComponentsExtension::class.java)
            ?: throw noExtension(project, "ApplicationAndroidComponentsExtension")
        val others = otherForbiddenApiGates(project)
        components.onVariants(components.selector().all()) { variant ->
            CodeGates.guarded(project) {
                val scan = scanTask(inputs, variant)
                val variantName = variant.name
                val variantBuildType = variant.buildType.orEmpty()
                val manifest = variant.artifacts.get(SingleArtifact.MERGED_MANIFEST)
                val variantNamespace = variant.namespace
                val variantApplicationId = variant.applicationId
                val variantDebuggable = variant.debuggable
                val aapt = variant.androidResources.aaptAdditionalParameters
                val taskName = "${CodeGates.MANIFEST_RULES}${CodeGates.cap(variantName)}"
                val reportPath = "${CodeGates.REPORTS}/manifest-rules-$variantName.txt"
                val rules = project.tasks.register(taskName, ManifestRulesTask::class.java) {
                    group = "verification"
                    description = "Checks the merged manifest of variant $variantName against the manifest rules."
                    mergedManifest.set(manifest)
                    exportedList.from(inputs.exportedList)
                    module.set(inputs.module)
                    buildType.set(variantBuildType)
                    namespace.set(variantNamespace)
                    applicationId.set(variantApplicationId)
                    debuggable.set(variantDebuggable)
                    aaptParameters.set(aapt)
                    problems.set(inputs.problems)
                    report.set(project.layout.buildDirectory.file(reportPath))
                }
                inputs.manifestChecked += variantName
                // Pre-installation: install<Variant> and Android Studio's deploy (AGP 9.5.3 LifecycleTasks).
                variant.lifecycleTasks.registerPreInstallation(scan, rules, *others.toTypedArray())
                // Every task that writes an APK or app bundle (critique 0.4); signing, universal APKs and
                // bundle-to-APK all read one of these.
                val c = CodeGates.cap(variantName)
                val producers = setOf("assemble$c", "bundle$c", "package$c", "package${c}Bundle")
                CodeGates.hook(project, producers, listOf(scan, rules, others))
            }
        }
    }

    fun library(inputs: CodeGateInputs) {
        val project = inputs.project
        val components = project.extensions.findByType(LibraryAndroidComponentsExtension::class.java)
            ?: throw noExtension(project, "LibraryAndroidComponentsExtension")
        components.onVariants(components.selector().all()) { variant ->
            CodeGates.guarded(project) {
                val scan = scanTask(inputs, variant)
                // Libraries have no package task: the AAR is written by bundle<V>Aar.
                val c = CodeGates.cap(variant.name)
                CodeGates.hook(project, setOf("assemble$c", "bundle${c}Aar"), scan)
            }
        }
    }

    /** The variant's forbidden-API scan, reading the variant's project-scope classes (jars and folders). */
    private fun scanTask(inputs: CodeGateInputs, variant: Variant): TaskProvider<ForbiddenApiTask> {
        val project = inputs.project
        val scannedName = variant.name
        // Test fixtures ship to other modules, but are not scanned yet (critique 0.5): refuse them by name.
        val fixtures = (variant as? HasTestFixtures)?.testFixtures != null
        val scanProblems = if (fixtures) {
            inputs.problems.map {
                it + "${project.path} variant $scannedName: test fixtures are enabled but not scanned yet"
            }
        } else {
            inputs.problems
        }
        val taskName = "forbiddenApi${CodeGates.cap(scannedName)}"
        val task = project.tasks.register(taskName, ForbiddenApiTask::class.java) {
            group = "verification"
            description = "Refuses forbidden API calls in the compiled classes of variant $scannedName."
            variantName.set(scannedName)
            module.set(inputs.module)
            grants.set(inputs.grants)
            problems.set(scanProblems)
            // Every variant compiles src/main.
            expectClasses.set(inputs.expectClasses(SourceSet.MAIN_SOURCE_SET_NAME))
            report.set(project.layout.buildDirectory.file("${CodeGates.REPORTS}/forbidden-api-$scannedName.txt"))
        }
        variant.artifacts.forScope(ScopedArtifacts.Scope.PROJECT).use(task)
            .toGet(ScopedArtifact.CLASSES, ForbiddenApiTask::jars, ForbiddenApiTask::dirs)
        inputs.scanned += scannedName
        return task
    }

    private fun noExtension(project: Project, type: String) = GradleException(
        "${Coverage.CODE}: ${project.path} applies an Android plugin, but the gates cannot find its " +
            "androidComponents extension ($type) with the Android Gradle Plugin classes they were given. Declare " +
            "the Android plugins in the root build file's plugins block (apply false), next to obhijatra.gates."
    )
}
