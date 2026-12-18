// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import org.gradle.api.GradleException
import org.gradle.api.Plugin
import org.gradle.api.Project
import org.gradle.api.artifacts.VersionCatalogsExtension
import org.gradle.api.attributes.Category
import org.gradle.api.attributes.Usage

/**
 * The build's own gates (ADR-18; CLAUDE.md "Gates that must stay on"). Applied once, in the root build file.
 *
 * Plain English: in every project, before anything is compiled, these tasks read what Gradle actually
 * resolved on every compile and runtime classpath, of every build variant and test, found by name:
 * - `googleFreeGate`: no Google Play services, Firebase, ML Kit or Material Components;
 * - `bouncyCastleGate`: one Bouncy Castle (older names are moved to the jdk18on family as classpaths are made);
 * - `engineBoundaryGate`: only `:engine:javarosa` compiles against or asks for JavaRosa; no `files()` jars on any classpath;
 * - `javaRosaPin`: JavaRosa pinned with `strictly()` and shipped at exactly that version everywhere.
 * Each fails with a named error, and also fails (OBHIJATRA_GATE_COVERAGE) if it cannot see a classpath it
 * must see. `obhijatraGates` runs them all. In the app, `runtimeComponents` lists every library that ships
 * (the licence gate's input). A banned Gradle plugin (google-services, Crashlytics and similar) stops the
 * build at once.
 */
class GatesPlugin : Plugin<Project> {
    override fun apply(target: Project) {
        if (target != target.rootProject) {
            throw GradleException("Apply the obhijatra.gates plugin in the root build file only.")
        }
        // The kotlin-dsl plugin gives Gradle's Action lambdas an implicit receiver (`this`).
        target.allprojects { wire(this) }
    }

    private fun wire(project: Project) {
        GoogleFree.BANNED_PLUGIN_IDS.forEach { id ->
            project.pluginManager.withPlugin(id) {
                throw GradleException(
                    "Google-free gate: ${project.path} applies the Gradle plugin '$id', which is not allowed " +
                        "(CLAUDE.md, ADR-18). Remove it."
                )
            }
        }
        // Added as each classpath is created, so it is in place before anything can resolve it.
        project.configurations.configureEach {
            if (isCanBeResolved && Classpaths.isInspected(name)) BouncyCastle.substituteIn(this)
        }
        Coverage.ANDROID_PLUGINS.forEach { id ->
            project.pluginManager.withPlugin(id) { addDesugaringClasspath(project) }
        }

        // Read when a gate runs, after every build file has been read.
        val facts = project.provider { Facts.collect(project) }
        val coverage = project.provider { Coverage.problems(project) }
        val required = project.provider { Coverage.required(project) }
        val allowed = project.provider { catalogueVersions(project, listOf("javarosa", "javarosaCollect")) }
        val asked = project.providers.gradleProperty("obhijatra.javarosa")

        val gates = Gates.REPORTS.map { (taskName, reportName) ->
            project.tasks.register(taskName, SupplyChainGateTask::class.java) {
                group = "verification"
                description = Gates.DESCRIPTIONS.getValue(taskName)
                gate.set(taskName)
                projectPath.set(project.path)
                this.facts.set(facts)
                requiredClasspaths.set(required)
                coverageProblems.set(coverage)
                askedJavaRosa.set(asked)
                allowedJavaRosa.set(allowed)
                report.set(project.layout.buildDirectory.file("reports/obhijatra/$reportName"))
            }
        }
        project.tasks.register(ALL_GATES) {
            group = "verification"
            description = "Runs every Obhijatra supply-chain gate in this project."
            dependsOn(gates)
        }
        project.tasks.named { it in HOOKS }.configureEach { dependsOn(gates) }

        project.pluginManager.withPlugin("com.android.application") {
            val components = project.tasks.register("runtimeComponents", RuntimeComponentsTask::class.java) {
                group = "verification"
                description = "Lists every library that ships inside the app (input for the licence gate)."
                this.facts.set(facts)
                requiredClasspaths.set(Coverage.SHIPPED_FLOOR)
                coverageProblems.set(coverage)
                report.set(project.layout.buildDirectory.file("reports/obhijatra/runtime-components.json"))
            }
            project.tasks.named { it == "check" || it == ALL_GATES }.configureEach { dependsOn(components) }
        }
    }

    /**
     * Android's `coreLibraryDesugaring` holds a library that ships inside the app when desugaring is on. The
     * gates read it through a copy (Classpaths.DESUGARING) that asks for each library's runtime form, as any
     * shipped classpath does, and that the name sweep and the Bouncy Castle move both cover.
     */
    private fun addDesugaringClasspath(project: Project) {
        val source = project.configurations.findByName("coreLibraryDesugaring") ?: return // Coverage reports it
        if (Classpaths.DESUGARING in project.configurations.names) return
        project.configurations.resolvable(Classpaths.DESUGARING) {
            extendsFrom(source)
            attributes {
                attribute(Usage.USAGE_ATTRIBUTE, project.objects.named(Usage::class.java, Usage.JAVA_RUNTIME))
                attribute(Category.CATEGORY_ATTRIBUTE, project.objects.named(Category::class.java, Category.LIBRARY))
            }
        }
    }

    /** The versions named [names] in the `libs` catalogue, in that order; empty if any is missing. */
    private fun catalogueVersions(project: Project, names: List<String>): List<String> {
        val catalogue = project.extensions.findByType(VersionCatalogsExtension::class.java)
            ?.find("libs")?.orElse(null) ?: return emptyList()
        val versions = names.map { catalogue.findVersion(it).orElse(null)?.requiredVersion }
        return if (versions.any { it.isNullOrEmpty() }) emptyList() else versions.filterNotNull()
    }

    companion object {
        const val ALL_GATES = "obhijatraGates"

        /** Tasks that wait for the gates: Android's preBuild (every variant), JVM classes, and check. */
        val HOOKS = setOf("preBuild", "classes", "testClasses", "check")
    }
}
