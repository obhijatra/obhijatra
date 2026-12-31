// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import org.gradle.api.GradleException
import org.gradle.api.Plugin
import org.gradle.api.Project
import org.gradle.api.artifacts.VersionCatalogsExtension

/**
 * The build's own gates (ADR-18; CLAUDE.md "Gates that must stay on"). Applied once, in the root build file.
 *
 * Plain English: in every project, before anything is compiled, these tasks read what Gradle actually
 * resolved on every compile and runtime classpath, of every build variant and test, found by name:
 * - `googleFreeGate`: no Google Play services, Firebase, ML Kit, Material Components or Google transport;
 * - `bouncyCastleGate`: one Bouncy Castle (older names are moved to the jdk18on family as classpaths are made);
 * - `engineBoundaryGate`: only `:engine:javarosa` compiles against, asks for or excludes JavaRosa; no `files()`
 *   jar or prebuilt file that can reach the app;
 * - `javaRosaPin`: JavaRosa pinned with `strictly()` and shipped at exactly that version everywhere.
 * Each fails with a named error, and also fails (OBHIJATRA_GATE_COVERAGE) if it cannot see a classpath it
 * must see, if a build other than build-logic is included, or if another build supplies a library.
 *
 * The code gates (Wave 1 step 2c; see CodeGates) then read what each project compiled:
 * - `forbiddenApiGate`: the compiled classes of every build variant (Android) or source set except `test` (JVM)
 *   use no network, process-starting, code-loading, reflection or WebView API unless ForbiddenApiGrants grants
 *   that rule to the module (IC-114, build plan 2.7; OBHIJATRA_FORBIDDEN_API);
 * - `manifestRules` (apps only): every variant's merged manifest exports exactly the components listed in
 *   docs/security/exported-components.md, every activity sets `android:taskAffinity=""`, only `debug` may be
 *   debuggable and only `benchmark` profileable (IC-117, SE-02; OBHIJATRA_MANIFEST_RULES).
 * They run before every APK, app bundle, library and jar is built and before installation, and fail
 * (OBHIJATRA_GATE_COVERAGE) if a build variant or source set they must see was not checked.
 *
 * `obhijatraGates` runs them all. In the app, `runtimeComponents` lists every library that ships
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
            description = "Runs every Obhijatra gate in this project: the supply-chain gates, the forbidden-API " +
                "gate and, in apps, the manifest rules."
            dependsOn(gates)
            // forbiddenApiGate, and manifestRules in apps (CodeGates); a live collection, so order does not matter.
            dependsOn(project.tasks.withType(CodeGateCoverageTask::class.java))
        }
        project.tasks.named { it in HOOKS || it.startsWith("compile") }.configureEach { dependsOn(gates) }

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

        // The forbidden-API gate and the manifest rules (Wave 1 step 2c), on what this project compiles.
        CodeGates.wire(project)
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

        /** Tasks that wait for the gates, besides every compile task: Android's preBuild, JVM classes, and check. */
        val HOOKS = setOf("preBuild", "classes", "testClasses", "check")
    }
}
