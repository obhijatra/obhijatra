// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import java.io.File
import org.gradle.api.Project

/**
 * Which resolved classpaths the gates read. They are found by name in every project, so a build type or
 * test component the gates have never seen (such as step 5's `benchmark` build type) is still covered.
 */
object Classpaths {
    /**
     * Android's `coreLibraryDesugaring`: libraries that AGP's L8 step turns into code inside the app, to back-port
     * Java APIs. The gates read this configuration itself, as AGP does, so a move or rule set on it is seen too.
     */
    const val DESUGARING = "coreLibraryDesugaring"

    private val TEST_RUNTIME_SUFFIXES = listOf(
        "UnitTestRuntimeClasspath",
        "AndroidTestRuntimeClasspath",
        "ScreenshotTestRuntimeClasspath",
        "TestFixturesRuntimeClasspath"
    )
    private val JVM_TEST_RUNTIMES = setOf("testRuntimeClasspath", "testFixturesRuntimeClasspath")

    fun isCompile(name: String): Boolean = name == "compileClasspath" || name.endsWith("CompileClasspath")

    fun isRuntime(name: String): Boolean =
        name == "runtimeClasspath" || name.endsWith("RuntimeClasspath") || name == DESUGARING

    /**
     * Build-time code whose output ships: annotation processors, KSP, kapt, and the Kotlin compiler with its plugins
     * (every Kotlin Gradle plugin configuration starts with "kotlin"). The gates do not read these classpaths'
     * libraries, but a `files()` jar on them is refused.
     */
    fun runsCode(name: String): Boolean = name.contains("AnnotationProcessor", ignoreCase = true) ||
        name.startsWith("kapt") || name.startsWith("ksp") || name.startsWith("kotlin")

    /** Every classpath the gates read: compile, runtime and the desugaring library. */
    fun isInspected(name: String): Boolean = isCompile(name) || isRuntime(name)

    /**
     * Runtime classpaths whose libraries ship inside the app: every runtime classpath except the known test
     * ones. An unknown name counts as shipping, so the licence gate sees too much rather than too little.
     */
    fun ships(name: String): Boolean =
        isRuntime(name) && name !in JVM_TEST_RUNTIMES && TEST_RUNTIME_SUFFIXES.none { name.endsWith(it) }
}

/**
 * Fail-closed checks that the gates see every project and build variant. A problem here stops every gate
 * with OBHIJATRA_GATE_COVERAGE, because a gate that cannot see a classpath must not pass.
 */
object Coverage {
    const val CODE = "OBHIJATRA_GATE_COVERAGE"

    val ANDROID_PLUGINS = listOf("com.android.application", "com.android.library")
    val JVM_PLUGINS = listOf("java", "org.jetbrains.kotlin.jvm")

    /** Plugins that add code or classpaths the gates are not wired for yet; using one needs the gates extended. */
    val UNWIRED_PLUGINS = listOf(
        "com.android.test",
        "com.android.dynamic-feature",
        "com.android.kotlin.multiplatform.library",
        "com.android.fused-library",
        "org.jetbrains.kotlin.multiplatform"
    )

    /** Classpaths that must be among those inspected (the floor), whatever else the name sweep finds. */
    val ANDROID_FLOOR = listOf(
        "debugCompileClasspath",
        "debugRuntimeClasspath",
        "releaseCompileClasspath",
        "releaseRuntimeClasspath",
        Classpaths.DESUGARING
    )
    val JVM_FLOOR = listOf("compileClasspath", "runtimeClasspath", "testCompileClasspath", "testRuntimeClasspath")

    /** The shipped classpaths the licence gate's input must include in the app. */
    val SHIPPED_FLOOR = listOf("debugRuntimeClasspath", "releaseRuntimeClasspath", Classpaths.DESUGARING)

    fun required(project: Project): List<String> = when {
        ANDROID_PLUGINS.any(project.pluginManager::hasPlugin) -> ANDROID_FLOOR
        JVM_PLUGINS.any(project.pluginManager::hasPlugin) -> JVM_FLOOR
        else -> emptyList()
    }

    /** Wiring problems found by looking at the project itself (read when a gate runs). */
    fun problems(project: Project): List<String> {
        val plugins = project.pluginManager
        val problems = UNWIRED_PLUGINS.filter(plugins::hasPlugin)
            .map { "${project.path} applies $it, which the gates are not wired for yet" }
            .toMutableList()
        val android = ANDROID_PLUGINS.any(plugins::hasPlugin)
        if (!android && JVM_PLUGINS.none(plugins::hasPlugin) && project.file("src").isDirectory) {
            problems += "${project.path} has a src folder but no Java, Kotlin or Android plugin the gates cover"
        }
        if (android && project.configurations.findByName("coreLibraryDesugaring") == null) {
            problems += "${project.path} has no coreLibraryDesugaring configuration for the gates to read"
        }
        if (project == project.rootProject && project.findProject(EngineBoundary.ENGINE_PROJECT) == null) {
            problems += "the engine project ${EngineBoundary.ENGINE_PROJECT} is missing, so the pin cannot be checked"
        }
        // Gradle builds a buildSrc folder by itself, before this build and with no gates, and its code can reach
        // every project's tasks.
        if (project == project.rootProject && File(project.rootDir, "buildSrc").exists()) {
            problems += "the build has a buildSrc folder, which Gradle builds without the gates; move that code into " +
                "build-logic"
        }
        val included = project.gradle.includedBuilds.map { it.name to it.projectDir }
        problems += includedBuildProblems(included, File(project.rootDir, "build-logic"))
        return problems
    }

    /**
     * Every included build except build-logic (the gates' own plugin build, which Gradle lists too) is a gap: its
     * projects have no gates, and a library built there reaches this build as a project, not as a library the gates
     * can read. Any build that supplies a library to a classpath the gates read, build-logic included, is also
     * caught there, as a Foreign fact (see gaps).
     */
    fun includedBuildProblems(builds: List<Pair<String, File>>, buildLogic: File): List<String> = builds
        .filter { (_, folder) -> folder.canonicalFile != buildLogic.canonicalFile }
        .map { (name, folder) -> "the included build '$name' ($folder) has no gates; wire them in before including it" }

    /**
     * All coverage problems: the wiring problems, every required classpath that was not inspected, every project from
     * another build found in a classpath, and test fixtures in an app, whose code the forbidden-call gate does not read.
     */
    fun gaps(required: List<String>, wiring: List<String>, facts: Facts): List<String> =
        wiring + required.filter { it !in facts.inspected }.map { "$it was not inspected" } +
            facts.foreign.distinct().map {
                "${it.configuration} has ${it.component} from the build ${it.build}, which has no gates"
            } +
            facts.fixtures.filter { Classpaths.ships(it.configuration) }.distinct().map {
                "${it.configuration} has the test fixtures of ${it.path}, which are for tests only and are not scanned"
            }
}
