// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import java.io.File
import org.gradle.api.GradleException
import org.gradle.api.Project
import org.gradle.api.provider.Provider
import org.gradle.api.tasks.SourceSet
import org.gradle.api.tasks.SourceSetContainer
import org.gradle.api.tasks.TaskProvider

/**
 * Wires the code gates (Wave 1 step 2c) into one project: the forbidden-API gate on its compiled classes, and in
 * apps the manifest rules on every variant's merged manifest. GatesPlugin calls [wire] for every project.
 *
 * Plain English: every project gets `forbiddenApiGate`, which depends on each of its scans and fails if a build
 * variant or source set it must see was not scanned. Plain Kotlin and Java modules get one scan per source set
 * (except `test`), run before their jar is built. Android modules are wired through AndroidWiring, the only file
 * that uses the Android Gradle Plugin's API; if that API cannot be loaded, the build stops with a plain
 * OBHIJATRA_GATE_COVERAGE message rather than silently skipping the gates.
 */
object CodeGates {
    const val FORBIDDEN_API_GATE = "forbiddenApiGate"
    const val MANIFEST_RULES = "manifestRules"

    /** Gradle's test-fixtures plugin: its code can ship to other modules, and it is not scanned yet. */
    const val TEST_FIXTURES_PLUGIN = "java-test-fixtures"

    /** The variants (Android) or source sets (JVM) that must always be checked. */
    val ANDROID_FLOOR = listOf("debug", "release")
    val JVM_FLOOR = listOf(SourceSet.MAIN_SOURCE_SET_NAME)

    /** Where every 2c report goes, under the project's build folder. */
    const val REPORTS = "reports/obhijatra"

    fun wire(project: Project) {
        val inputs = CodeGateInputs(project)
        // Registered first, and depending on a live collection of scans (critique 1.2): scans registered later by
        // the JVM or Android wiring are included, whatever order the plugins are applied in.
        val gate = project.tasks.register(FORBIDDEN_API_GATE, CodeGateCoverageTask::class.java) {
            group = "verification"
            description = "Fails unless every build variant (Android) or source set (JVM) of this project was " +
                "scanned by the forbidden-API gate, and every scan passed."
            gateName.set(FORBIDDEN_API_GATE)
            projectPath.set(project.path)
            required.set(project.provider { floor(project) })
            wired.set(project.provider { inputs.scanned.toList() })
            problems.set(inputs.problems)
            report.set(project.layout.buildDirectory.file("$REPORTS/forbidden-api-gate.txt"))
            dependsOn(project.tasks.withType(ForbiddenApiTask::class.java))
        }
        // check runs both aggregates (manifestRules exists in apps only); obhijatraGates does too (GatesPlugin).
        hook(project, setOf("check"), project.tasks.withType(CodeGateCoverageTask::class.java))

        project.pluginManager.withPlugin("java") { jvm(inputs, gate) }
        project.pluginManager.withPlugin("com.android.application") {
            project.tasks.register(MANIFEST_RULES, CodeGateCoverageTask::class.java) {
                group = "verification"
                description = "Fails unless every build variant of this app had its merged manifest checked " +
                    "against the manifest rules, and every check passed."
                gateName.set(MANIFEST_RULES)
                projectPath.set(project.path)
                required.set(ANDROID_FLOOR)
                wired.set(project.provider { inputs.manifestChecked.toList() })
                problems.set(inputs.problems)
                report.set(project.layout.buildDirectory.file("$REPORTS/manifest-rules-gate.txt"))
                dependsOn(project.tasks.withType(ManifestRulesTask::class.java))
            }
            guarded(project) { AndroidWiring.application(inputs) }
        }
        project.pluginManager.withPlugin("com.android.library") {
            guarded(project) { AndroidWiring.library(inputs) }
        }
    }

    /**
     * Runs [block], which uses the Android Gradle Plugin's API. The gates compile against that API but do not
     * bring it: they use the classes of the Android Gradle Plugin the build itself loaded. If those cannot be
     * loaded here (the plugins were loaded apart), the build stops with a named coverage error.
     */
    internal fun guarded(project: Project, block: () -> Unit) {
        try {
            block()
        } catch (error: LinkageError) {
            throw GradleException(
                "${Coverage.CODE}: ${project.path} applies an Android plugin, but the gates cannot load the " +
                    "Android Gradle Plugin's API (${error.message}). Declare the Android plugins in the root " +
                    "build file's plugins block (apply false), next to obhijatra.gates, so both load together.",
                error
            )
        }
    }

    /** Makes the tasks named in [names], when they exist, depend on [dependency]. Lazy: nothing is created. */
    internal fun hook(project: Project, names: Set<String>, dependency: Any) {
        project.tasks.named { it in names }.configureEach { dependsOn(dependency) }
    }

    /** A Gradle task-name part: "debug" becomes "Debug". */
    internal fun cap(name: String): String = name.replaceFirstChar { it.uppercaseChar() }

    /** The floor for this project: debug and release in Android modules, main in JVM modules, else nothing. */
    private fun floor(project: Project): List<String> = when {
        Coverage.ANDROID_PLUGINS.any(project.pluginManager::hasPlugin) -> ANDROID_FLOOR
        Coverage.JVM_PLUGINS.any(project.pluginManager::hasPlugin) -> JVM_FLOOR
        else -> emptyList()
    }

    /**
     * JVM modules (`java`, which Kotlin JVM and java-library apply): one scan per source set except `test`, each
     * reading the source set's whole output (classes and resources, critique 0.11). The jar waits for the scan of
     * `main`, which is what it packs; assemble waits for every scan.
     */
    private fun jvm(inputs: CodeGateInputs, gate: TaskProvider<CodeGateCoverageTask>) {
        val project = inputs.project
        val sourceSets = project.extensions.getByType(SourceSetContainer::class.java)
        sourceSets.matching { it.name != SourceSet.TEST_SOURCE_SET_NAME }.configureEach {
            val sourceSet = this
            val scan = project.tasks.register("forbiddenApi${cap(sourceSet.name)}", ForbiddenApiTask::class.java) {
                group = "verification"
                description = "Refuses forbidden API calls in the compiled classes of source set ${sourceSet.name}."
                classesDirs.from(sourceSet.output)
                variantName.set(sourceSet.name)
                module.set(inputs.module)
                grants.set(inputs.grants)
                problems.set(inputs.problems)
                expectClasses.set(inputs.expectClasses(sourceSet.name))
                report.set(project.layout.buildDirectory.file("$REPORTS/forbidden-api-${sourceSet.name}.txt"))
            }
            inputs.scanned += sourceSet.name
            if (sourceSet.name == SourceSet.MAIN_SOURCE_SET_NAME) hook(project, setOf("jar"), scan)
        }
        hook(project, setOf("assemble"), gate)
    }
}

/**
 * What every code-gate task of one project shares, read lazily when a task runs (after every build file has been
 * read), in 2b's style: the module's folder, this module's grants, the coverage problems, and the exported-
 * components list. Also records which variants and source sets were wired, for the aggregates.
 */
internal class CodeGateInputs(val project: Project) {
    /** The variants or source sets given a forbidden-API scan. */
    val scanned: MutableSet<String> = sortedSetOf()

    /** The app variants given a manifest-rules check. */
    val manifestChecked: MutableSet<String> = sortedSetOf()

    /** The module's folder from the repository root ("android/app"), or "" if the gates cannot place it. */
    val module: Provider<String> = project.provider { moduleOf(project.projectDir).orEmpty() }

    /** This module's grants, one Grant.line() each. */
    val grants: Provider<List<String>> = project.provider {
        ForbiddenApiGrants.ALL.filter { it.module == module.get() }.map { it.line() }
    }

    /** The exported-components list in the repository, or no file if the repository root is unknown. */
    val exportedList: Provider<List<File>> = project.provider {
        listOfNotNull(root()?.let { File(it, Repository.EXPORTED_COMPONENTS) })
    }

    /** Coverage problems: 2b's wiring checks, test fixtures, an unplaceable build, and grant-list problems. */
    val problems: Provider<List<String>> = project.provider { collectProblems() }

    /** True if src/<sourceSet> holds Kotlin or Java files, so a scan that reads no classes is a coverage gap. */
    fun expectClasses(sourceSet: String): Provider<Boolean> = project.provider {
        File(project.projectDir, "src/$sourceSet").walkTopDown().any { it.isFile && it.extension in SOURCES }
    }

    private fun collectProblems(): List<String> = buildList {
        addAll(Coverage.problems(project))
        if (project.pluginManager.hasPlugin(CodeGates.TEST_FIXTURES_PLUGIN)) {
            add("${project.path} applies ${CodeGates.TEST_FIXTURES_PLUGIN}: test fixtures are not scanned yet")
        }
        if (moduleOf(project.projectDir) == null) {
            add(
                "cannot place this build in the repository: the gates must come from the included build " +
                    "<repo>/${Repository.BUILD_LOGIC}"
            )
        }
        val buildFolder = moduleOf(project.rootDir)
        if (buildFolder != null) {
            val modules = project.rootProject.allprojects.mapNotNull { moduleOf(it.projectDir) }.toSet()
            addAll(ForbiddenApiGrants.problems(ForbiddenApiGrants.ALL, buildFolder, modules))
        }
    }

    private fun moduleOf(folder: File): String? = Repository.moduleId(root(), folder)

    private fun root(): File? = Repository.root(project.gradle.includedBuilds.map { it.projectDir })

    private companion object {
        val SOURCES = setOf("kt", "java")
    }
}

/** Every other project's forbidden-API aggregate, as task paths (the root project's is ":forbiddenApiGate"). */
internal fun otherForbiddenApiGates(project: Project): List<String> = project.rootProject.allprojects
    .filter { it != project }
    .map { other -> "${other.path.removeSuffix(":")}:${CodeGates.FORBIDDEN_API_GATE}" }
