// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import org.gradle.api.GradleException
import org.gradle.api.Project
import org.gradle.api.artifacts.ExternalDependency
import org.gradle.api.artifacts.FileCollectionDependency
import org.gradle.api.artifacts.ModuleDependency
import org.gradle.api.artifacts.component.ModuleComponentIdentifier
import org.gradle.api.artifacts.component.ModuleComponentSelector
import org.gradle.api.artifacts.component.ProjectComponentIdentifier
import org.gradle.api.artifacts.result.ResolvedComponentResult
import org.gradle.api.artifacts.result.ResolvedDependencyResult
import org.gradle.api.artifacts.result.UnresolvedDependencyResult

/** A library in a resolved classpath, and whether a `force` or a resolution rule chose its version. */
data class Component(
    val configuration: String,
    val group: String,
    val name: String,
    val version: String,
    val forced: Boolean,
    val byRule: Boolean
) {
    val coordinate: String get() = "$group:$name:$version"
}

/** A library the project asks for directly: an edge from the root of a resolved classpath. */
data class Edge(
    val configuration: String,
    val group: String,
    val name: String,
    val constraint: Boolean,
    val strict: String,
    val required: String,
    val preferred: String,
    val rejected: List<String>,
    val selected: String
)

/** A request for one library that Gradle answered with a different library or a project (a substitution). */
data class Swap(val configuration: String, val group: String, val name: String, val selected: String)

/** A project from another build (an included build) in a resolved classpath: the gates cannot see into it. */
data class Foreign(val configuration: String, val component: String, val build: String)

/** A project of this build in a resolved classpath (JavaRosaPin needs to know where the engine ships). */
data class ProjectNode(val configuration: String, val path: String)

/** The test fixtures of a project of this build (code for the tests of several modules) in a resolved classpath. */
data class Fixtures(val configuration: String, val path: String)

/** A prebuilt file (a jar, an AAR, a native library) that a project publishes from outside its build folder. */
data class Prebuilt(val configuration: String, val file: String)

/**
 * A dependency, constraint or exclude rule on one of ODK's libraries, written on one of the project's own
 * configurations. An exclude rule with no group is recorded too (group "*"), because it could match JavaRosa.
 */
data class Declared(val configuration: String, val group: String, val name: String, val kind: String)

/**
 * Everything the supply-chain gates know about one project. Gradle tasks receive it as plain text lines
 * (one fact per line, fields separated by tabs), so the inputs are simple to compare and to read in a report.
 */
data class Facts(
    val inspected: List<String> = emptyList(),
    val components: List<Component> = emptyList(),
    val edges: List<Edge> = emptyList(),
    val declared: List<Declared> = emptyList(),
    val fileDependencies: List<String> = emptyList(),
    val swaps: List<Swap> = emptyList(),
    val foreign: List<Foreign> = emptyList(),
    val projects: List<ProjectNode> = emptyList(),
    val prebuilt: List<Prebuilt> = emptyList(),
    val fixtures: List<Fixtures> = emptyList()
) {
    operator fun plus(other: Facts) = Facts(
        inspected + other.inspected,
        components + other.components,
        edges + other.edges,
        declared + other.declared,
        fileDependencies + other.fileDependencies,
        swaps + other.swaps,
        foreign + other.foreign,
        projects + other.projects,
        prebuilt + other.prebuilt,
        fixtures + other.fixtures
    )

    fun toLines(): List<String> = inspected.map { line(INSPECTED, it) } +
        components.map {
            line(COMPONENT, it.configuration, it.group, it.name, it.version, "${it.forced}", "${it.byRule}")
        } +
        edges.map {
            val fields = listOf(it.configuration, it.group, it.name, "${it.constraint}") +
                listOf(it.strict, it.required, it.preferred, it.selected) + it.rejected
            line(EDGE, *fields.toTypedArray())
        } +
        declared.map { line(DECLARED, it.configuration, it.group, it.name, it.kind) } +
        fileDependencies.map { line(FILE, it) } +
        swaps.map { line(SWAP, it.configuration, it.group, it.name, it.selected) } +
        foreign.map { line(FOREIGN, it.configuration, it.component, it.build) } +
        projects.map { line(PROJECT, it.configuration, it.path) } +
        prebuilt.map { line(PREBUILT, it.configuration, it.file) } +
        fixtures.map { line(FIXTURES, it.configuration, it.path) }

    companion object {
        private const val SEPARATOR = "\t"
        private const val INSPECTED = "inspected"
        private const val COMPONENT = "component"
        private const val EDGE = "edge"
        private const val DECLARED = "declared"
        private const val FILE = "file"
        private const val SWAP = "swap"
        private const val FOREIGN = "foreign"
        private const val PROJECT = "project"
        private const val PREBUILT = "prebuilt"
        private const val FIXTURES = "fixtures"

        /** How Gradle and the Android Gradle Plugin end the name under which a project offers its test fixtures. */
        private const val FIXTURES_CAPABILITY = "-test-fixtures"
        const val EXCLUDE = "exclude rule"
        const val CANNOT_RESOLVE = "OBHIJATRA_CANNOT_RESOLVE"

        private fun line(vararg fields: String) = fields.joinToString(SEPARATOR)

        fun parse(lines: List<String>): Facts {
            val inspected = mutableListOf<String>()
            val components = mutableListOf<Component>()
            val edges = mutableListOf<Edge>()
            val declared = mutableListOf<Declared>()
            val files = mutableListOf<String>()
            val swaps = mutableListOf<Swap>()
            val foreign = mutableListOf<Foreign>()
            val projects = mutableListOf<ProjectNode>()
            val prebuilt = mutableListOf<Prebuilt>()
            val fixtures = mutableListOf<Fixtures>()
            for (text in lines) {
                val f = text.split(SEPARATOR)
                when {
                    f[0] == INSPECTED && f.size == 2 -> inspected += f[1]

                    f[0] == COMPONENT && f.size == 7 ->
                        components += Component(f[1], f[2], f[3], f[4], f[5].toBooleanStrict(), f[6].toBooleanStrict())

                    f[0] == EDGE && f.size >= 9 ->
                        edges += Edge(f[1], f[2], f[3], f[4].toBooleanStrict(), f[5], f[6], f[7], f.drop(9), f[8])

                    f[0] == DECLARED && f.size == 5 -> declared += Declared(f[1], f[2], f[3], f[4])

                    f[0] == FILE && f.size == 2 -> files += f[1]

                    f[0] == SWAP && f.size == 5 -> swaps += Swap(f[1], f[2], f[3], f[4])

                    f[0] == FOREIGN && f.size == 4 -> foreign += Foreign(f[1], f[2], f[3])

                    f[0] == PROJECT && f.size == 3 -> projects += ProjectNode(f[1], f[2])

                    f[0] == PREBUILT && f.size == 3 -> prebuilt += Prebuilt(f[1], f[2])

                    f[0] == FIXTURES && f.size == 3 -> fixtures += Fixtures(f[1], f[2])

                    else -> throw GradleException("Obhijatra gates: unreadable fact line '$text'")
                }
            }
            return Facts(inspected, components, edges, declared, files, swaps, foreign, projects, prebuilt, fixtures)
        }

        /**
         * Resolves every classpath of [project] that the gates inspect (Classpaths.isInspected) and reads the
         * dependencies and exclude rules written on every configuration. Called when a gate runs, after all build
         * files are read.
         */
        fun collect(project: Project): List<String> {
            val configurations = project.configurations.toList().sortedBy { it.name }
            val graphs = configurations
                .filter { it.isCanBeResolved && Classpaths.isInspected(it.name) }
                .map { ofGraph(it.name, it.incoming.resolutionResult.root) }
            val declared = configurations.flatMap { configuration ->
                val name = configuration.name
                val excludes = configuration.excludeRules +
                    configuration.dependencies.filterIsInstance<ModuleDependency>().flatMap { it.excludeRules }
                configuration.dependencies.filterIsInstance<ExternalDependency>()
                    .map { Declared(name, it.group.orEmpty(), it.name, "dependency") } +
                    configuration.dependencyConstraints.map {
                        Declared(name, it.group.orEmpty(), it.name, "constraint")
                    } +
                    excludes.map { Declared(name, it.group.orEmpty().ifEmpty { "*" }, it.module ?: "*", EXCLUDE) }
            }.filter { EngineBoundary.isOdk(it.group) || it.group == "*" }
            // Named where the jar is declared, found through every configuration that reaches a classpath the gates
            // read, that another project can consume, or that runs code during the build (Classpaths.runsCode). A
            // configuration none of these extends (AGP's androidJdkImage holds the SDK's own system image) is not read.
            val files = configurations
                .filter {
                    (it.isCanBeResolved && Classpaths.isInspected(it.name)) || it.isCanBeConsumed ||
                        Classpaths.runsCode(it.name)
                }
                .flatMap { configuration -> configuration.hierarchy }
                .filter { configuration -> configuration.dependencies.any { it is FileCollectionDependency } }
                .map { it.name }
                .distinct()
                .sorted()
            val all = graphs.fold(Facts()) { left, right -> left + right }
            return all.copy(declared = declared, fileDependencies = files, prebuilt = prebuilt(project)).toLines()
        }

        private val PREBUILT_TYPES = setOf("jar", "aar", "so", "apk", "zip", "klib", "dex")

        /**
         * Prebuilt files a project publishes from outside its build folder, such as a module that only hands out
         * a vendor jar or AAR (the old "import .JAR/.AAR package" pattern). Android projects are skipped: AGP
         * publishes only its own build outputs, and reading its outputs early is not supported.
         */
        private fun prebuilt(project: Project): List<Prebuilt> {
            if (Coverage.ANDROID_PLUGINS.any(project.pluginManager::hasPlugin)) return emptyList()
            val buildFolder = project.layout.buildDirectory.get().asFile.canonicalFile
            return project.configurations.filter { it.isCanBeConsumed }.flatMap { configuration ->
                val artifacts = configuration.allArtifacts + configuration.outgoing.variants.flatMap { it.artifacts }
                artifacts.map { it.file }
                    .filter { it.extension in PREBUILT_TYPES && !it.canonicalFile.startsWith(buildFolder) }
                    .map { Prebuilt(configuration.name, it.relativeToOrSelf(project.projectDir).path) }
            }.distinct().sortedBy { "${it.configuration} ${it.file}" }
        }

        /**
         * The libraries, direct edges, substitutions and projects (of this build and of others) of one resolved
         * classpath, walking the whole graph from its root. Version constraints add no library, so they are not walked. Anything that cannot be resolved
         * stops the gates with CANNOT_RESOLVE, because a gate must never pass on a graph it cannot see.
         */
        fun ofGraph(configuration: String, root: ResolvedComponentResult): Facts {
            val components = mutableListOf<Component>()
            val swaps = mutableListOf<Swap>()
            val foreign = mutableListOf<Foreign>()
            val projects = mutableListOf<ProjectNode>()
            val fixtures = mutableSetOf<Fixtures>()
            val home = (root.id as? ProjectComponentIdentifier)?.build?.buildPath
            val seen = mutableSetOf(root.id)
            val queue = ArrayDeque(listOf(root))
            while (queue.isNotEmpty()) {
                for (dependency in queue.removeFirst().dependencies) {
                    if (dependency is UnresolvedDependencyResult) {
                        throw GradleException(
                            "$CANNOT_RESOLVE: $configuration cannot resolve ${dependency.attempted.displayName}: " +
                                "${dependency.failure.message}"
                        )
                    }
                    if (dependency.isConstraint || dependency !is ResolvedDependencyResult) continue
                    val selected = dependency.selected
                    val asked = dependency.requested
                    val answer = selected.id
                    val same = answer is ModuleComponentIdentifier && asked is ModuleComponentSelector &&
                        answer.group == asked.group && answer.module == asked.module
                    if (asked is ModuleComponentSelector && !same) {
                        swaps += Swap(configuration, asked.group, asked.module, answer.displayName)
                    }
                    // Before the next line: a project can be there twice, as itself and as its fixtures.
                    val path = (selected.id as? ProjectComponentIdentifier)?.projectPath
                    val offers = dependency.resolvedVariant.capabilities
                    if (path != null && offers.any { it.name.endsWith(FIXTURES_CAPABILITY) }) {
                        fixtures += Fixtures(configuration, path)
                    }
                    if (!seen.add(selected.id)) continue
                    queue.addLast(selected)
                    val id = selected.id
                    if (id is ModuleComponentIdentifier) {
                        val reason = selected.selectionReason
                        components += Component(
                            configuration,
                            id.group,
                            id.module,
                            id.version,
                            reason.isForced,
                            reason.isSelectedByRule
                        )
                    } else if (id is ProjectComponentIdentifier && id.build.buildPath != home) {
                        foreign += Foreign(configuration, id.displayName, id.build.buildPath)
                    } else if (id is ProjectComponentIdentifier) {
                        projects += ProjectNode(configuration, id.projectPath)
                    }
                }
            }
            val edges = root.dependencies.mapNotNull { dependency ->
                val requested = dependency.requested as? ModuleComponentSelector ?: return@mapNotNull null
                val selected = (dependency as? ResolvedDependencyResult)?.selected?.id
                val version = requested.versionConstraint
                Edge(
                    configuration,
                    requested.group,
                    requested.module,
                    dependency.isConstraint,
                    version.strictVersion,
                    version.requiredVersion,
                    version.preferredVersion,
                    version.rejectedVersions,
                    (selected as? ModuleComponentIdentifier)?.version ?: selected?.displayName.orEmpty()
                )
            }
            return Facts(
                inspected = listOf(configuration),
                components = components.sortedBy { it.coordinate },
                edges = edges.sortedBy { "${it.group}:${it.name}:${it.constraint}" },
                swaps = swaps.distinct().sortedBy { "${it.group}:${it.name}:${it.selected}" },
                foreign = foreign.sortedBy { it.component },
                projects = projects.sortedBy { it.path },
                fixtures = fixtures.sortedBy { it.path }
            )
        }
    }
}
