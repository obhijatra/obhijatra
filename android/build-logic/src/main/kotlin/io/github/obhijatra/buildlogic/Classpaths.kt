// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import org.gradle.api.Project

/**
 * Which resolved classpaths the gates read. They are found by name in every project, so a build type or
 * test component the gates have never seen (such as step 5's `benchmark` build type) is still covered.
 */
object Classpaths {
    /** A resolvable copy of Android's `coreLibraryDesugaring`: a library the app would ship to back-port Java APIs. */
    const val DESUGARING = "obhijatraDesugaringClasspath"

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
        return problems
    }

    /** All coverage problems: the wiring problems, then every required classpath that was not inspected. */
    fun gaps(required: List<String>, wiring: List<String>, facts: Facts): List<String> =
        wiring + required.filter { it !in facts.inspected }.map { "$it was not inspected" }
}
