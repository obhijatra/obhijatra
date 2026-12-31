// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import java.io.File
import org.gradle.api.GradleException
import org.gradle.api.Project
import org.gradle.api.provider.Provider
import org.gradle.api.tasks.SourceSet
import org.gradle.api.tasks.SourceSetContainer

/**
 * Connects the gate against forbidden calls with everything that a project compiles, and the manifest rules with every
 * build variant of an app.
 *
 * Every project has `forbiddenApiGate`, an app also `manifestRules`. Each waits for the checks of all variants and is
 * part of `check` and `obhijatraGates`. An app cannot be packed or installed before its own checks and those of the
 * other modules' code that goes into it have passed (AndroidWiring).
 *
 * Code for tests is not read, neither tests nor test fixtures (what the tests of several modules share): it opens
 * sockets to made-up servers, starts the real one, and looks into Android by reflection, and none of it is on a phone
 * that people use. That fixtures never get into an app is a rule of its own (Coverage.gaps).
 */
object CodeGates {
    const val FORBIDDEN_API_GATE = "forbiddenApiGate"
    const val MANIFEST_RULES = "manifestRules"
    const val REPORTS = "reports/obhijatra"

    /** The variants, or source sets of a plain module, that must always have been checked. */
    val ANDROID_FLOOR = listOf("debug", "release")
    val JVM_FLOOR = listOf(SourceSet.MAIN_SOURCE_SET_NAME)

    /** The source sets that hold code for tests. */
    private val forTests = setOf(SourceSet.TEST_SOURCE_SET_NAME, "testFixtures")

    fun wire(project: Project) {
        val inputs = CodeGateInputs(project)
        aggregate(inputs, FORBIDDEN_API_GATE, inputs.scanned) { floor(project) }
            .configure { dependsOn(project.tasks.withType(ForbiddenApiTask::class.java)) }
        hook(project, setOf("check"), project.tasks.withType(CodeGateCoverageTask::class.java))

        project.pluginManager.withPlugin("java") { jvm(inputs) }
        project.pluginManager.withPlugin("com.android.application") {
            aggregate(inputs, MANIFEST_RULES, inputs.manifestChecked) { ANDROID_FLOOR }
                .configure { dependsOn(project.tasks.withType(ManifestRulesTask::class.java)) }
            guarded(project) { AndroidWiring.application(inputs) }
        }
        project.pluginManager.withPlugin("com.android.library") {
            guarded(project) { AndroidWiring.library(inputs) }
        }
    }

    private fun aggregate(inputs: CodeGateInputs, gate: String, checked: Set<String>, floor: () -> List<String>) =
        inputs.project.tasks.register(gate, CodeGateCoverageTask::class.java) {
            group = "verification"
            description = "Waits for this check of every build variant and fails if one has none."
            gateName.set(gate)
            projectPath.set(inputs.project.path)
            required.set(inputs.project.provider(floor))
            wired.set(inputs.project.provider { checked.toList() })
            problems.set(inputs.problems)
            report.set(inputs.project.layout.buildDirectory.file("$REPORTS/$gate.txt"))
        }

    /**
     * Runs [block], which uses the interface of the Android Gradle Plugin. The gates are compiled against it but use
     * the plugin that the build has loaded. If that is not to be had, the build stops, rather than go on unchecked.
     */
    internal fun guarded(project: Project, block: () -> Unit) {
        try {
            block()
        } catch (error: LinkageError) {
            throw GradleException(
                "${Coverage.CODE}: ${project.path} is an Android module, but the gates cannot load the Android " +
                    "Gradle Plugin (${error.message}). It has to be named in the plugins block of the root build " +
                    "file (apply false), beside obhijatra.gates.",
                error
            )
        }
    }

    /** Makes the tasks with these names, if there are such, wait for [dependency]. Creates nothing. */
    internal fun hook(project: Project, names: Set<String>, dependency: Any) {
        project.tasks.named { it in names }.configureEach { dependsOn(dependency) }
    }

    internal fun cap(name: String): String = name.replaceFirstChar { it.uppercaseChar() }

    internal fun scanOf(variant: String): String = "forbiddenApi${cap(variant)}"

    private fun floor(project: Project): List<String> = when {
        Coverage.ANDROID_PLUGINS.any(project.pluginManager::hasPlugin) -> ANDROID_FLOOR
        Coverage.JVM_PLUGINS.any(project.pluginManager::hasPlugin) -> JVM_FLOOR
        else -> emptyList()
    }

    /** Plain Kotlin and Java: one scan for each source set, of its classes and its resources. */
    private fun jvm(inputs: CodeGateInputs) {
        val project = inputs.project
        val sourceSets = project.extensions.getByType(SourceSetContainer::class.java)
        sourceSets.matching { it.name !in forTests }.configureEach {
            val sourceSet = this
            inputs.sourceFolders += project.provider { sourceSet.allSource.srcDirs }
            inputs.scan(sourceSet.name, readsMain = sourceSet.name == SourceSet.MAIN_SOURCE_SET_NAME) {
                classesDirs.from(sourceSet.output)
                expectClasses.set(inputs.hasCode(sourceSet.name))
            }
        }
        hook(project, setOf("assemble"), project.tasks.named(FORBIDDEN_API_GATE))
    }

    /**
     * What an app that is built as one of [buildTypes] (its own first, then those it takes from modules that have not
     * got it) needs of the other projects: the scans of the variants that go into it. Where a project has no variant
     * of these names, as a plain module, everything of it. Read when all projects are set up.
     */
    internal fun scansOfOthers(project: Project, buildTypes: List<String>): List<String> =
        project.rootProject.allprojects.filter { it != project }.map { other ->
            val tasks = other.tasks.names
            val task = buildTypes.map(::scanOf).firstOrNull { it in tasks } ?: FORBIDDEN_API_GATE
            "${other.path.removeSuffix(":")}:$task"
        }
}

/**
 * What the checks of one project share. All of it is read late, when every build file has had its say.
 */
internal class CodeGateInputs(val project: Project) {
    /** The variants or source sets whose code is scanned, and the app variants whose manifest is checked. */
    val scanned: MutableSet<String> = sortedSetOf()
    val manifestChecked: MutableSet<String> = sortedSetOf()

    /** The folders that the scanned code comes from. */
    val sourceFolders: MutableList<Provider<out Collection<File>>> = mutableListOf()

    val module: Provider<String> = project.provider { folderOf(project).orEmpty() }

    private val grants: Provider<List<Grant>> = project.provider {
        ForbiddenApiGrants.ALL.filter { it.moduleIn(modules()) == module.get() }
    }

    /** The pages that the manifest is compared with; none if this build is not in its repository. */
    val lists: Provider<List<File>> = project.provider {
        root()?.let { top -> ReviewedList.entries.map { File(top, it.path) } }.orEmpty()
    }

    val problems: Provider<List<String>> = project.provider {
        buildList {
            addAll(Coverage.problems(project))
            val top = root()
            if (top == null || module.get().isEmpty()) {
                add(
                    "nobody knows where ${project.path} is in the repository: the gates must come from ${Repository.BUILD_LOGIC}"
                )
            } else {
                val isRoot = project == project.rootProject
                for (owner in listOfNotNull(module.get(), "".takeIf { isRoot })) {
                    addAll(ForbiddenApiGrants.problems(owner, modules()) { File(top, it).isFile })
                }
                if (grants.get().isNotEmpty()) {
                    addAll(foldersOutside(project.projectDir, sourceFolders.flatMap { it.get() }))
                }
            }
        }
    }

    fun scan(variant: String, readsMain: Boolean, configure: ForbiddenApiTask.() -> Unit) =
        project.tasks.register(CodeGates.scanOf(variant), ForbiddenApiTask::class.java) {
            group = "verification"
            description = "Refuses forbidden calls in the compiled code of $variant."
            variantName.set(variant)
            module.set(this@CodeGateInputs.module)
            grants.set(this@CodeGateInputs.grants.map { all -> all.map { it.line() } })
            problems.set(this@CodeGateInputs.problems)
            this.readsMain.set(readsMain)
            report.set(project.layout.buildDirectory.file("${CodeGates.REPORTS}/forbidden-api-$variant.txt"))
            configure()
        }.also { scanned += variant }

    fun hasCode(sourceSet: String): Provider<Boolean> = project.provider {
        File(project.projectDir, "src/$sourceSet").walkTopDown().any {
            it.isFile && it.extension in setOf("kt", "java")
        }
    }

    private fun modules(): List<String> = project.rootProject.allprojects.mapNotNull(::folderOf)

    private fun folderOf(project: Project): String? = Repository.folder(root(), project.projectDir)

    private fun root(): File? = Repository.root(project.gradle.includedBuilds.map { it.projectDir })

    companion object {
        /**
         * What a module may do counts for all that is compiled with it. So code that is not in its folder, where its
         * reviewers do not see it, must not be compiled with a module that has a grant.
         */
        fun foldersOutside(module: File, folders: Collection<File>): List<String> = folders.map { it.canonicalFile }
            .filterNot { it.startsWith(module.canonicalFile) }.distinct().sorted()
            .map { "the module has a grant, but compiles code from outside its folder: $it" }
    }
}
