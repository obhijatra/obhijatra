// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

/**
 * The resolved engine boundary (ADR-18 D2.2, IC-169). Only `:engine:javarosa` may compile against JavaRosa,
 * ask for it, or exclude it (an exclusion would let another library take its place unseen); and no other project
 * may write an exclusion with no group, which could match JavaRosa. Every other
 * project and build variant is checked on what Gradle actually resolved, so no spelling in a build file can
 * hide it. JavaRosa is identified by ODK's Maven groups, never by its name: the text check
 * (tools/ci/check_engine_boundary.py) also reads this folder.
 *
 * Also: no `files(...)` or `fileTree(...)` dependency may reach a classpath the gates read, a configuration
 * another project can consume, or build-time code (annotation processors, the Kotlin compiler and its plugins),
 * whether declared there or on a configuration it extends (such as `implementation`); and no JVM or plain project
 * may publish a prebuilt jar or AAR from outside its build folder. Such files bypass dependency verification, the
 * licence gate and every check here.
 */
object EngineBoundary {
    const val CODE = "OBHIJATRA_ENGINE_BOUNDARY"
    const val FILE_CODE = "OBHIJATRA_FILE_DEPENDENCY"
    const val ENGINE_PROJECT = ":engine:javarosa"
    private const val NO_GROUP_HINT = "name the group: an exclusion with no group could remove JavaRosa"

    /** ODK's Maven groups and every group below them (JavaRosa 2.x was published under the second). */
    val ODK_GROUPS = listOf("org.getodk", "org.opendatakit")

    fun isOdk(group: String): Boolean = ODK_GROUPS.any { group == it || group.startsWith("$it.") }

    fun problems(projectPath: String, facts: Facts): List<String> {
        if (projectPath == ENGINE_PROJECT) return emptyList()
        val compiled = facts.components
            .filter { isOdk(it.group) && Classpaths.isCompile(it.configuration) }
            .map {
                "$projectPath ${it.configuration} has ${it.coordinate} (only $ENGINE_PROJECT may compile against it)"
            }
        // Constraint edges are skipped: dependency locking adds them, and they bring in no library.
        val asked = facts.edges
            .filter { isOdk(it.group) && !it.constraint }
            .map { "$projectPath ${it.configuration} asks directly for ${it.group}:${it.name}" }
        val declared = facts.declared
            .filter { isOdk(it.group) || (it.kind == Facts.EXCLUDE && it.group == "*") }
            .map {
                val article = if (it.kind.first() in "aeiou") "an" else "a"
                val hint = if (it.group == "*") " ($NO_GROUP_HINT)" else ""
                "$projectPath ${it.configuration} declares $article ${it.kind} on ${it.group}:${it.name}$hint"
            }
        return (compiled + asked + declared).distinct()
    }

    fun fileProblems(projectPath: String, facts: Facts): List<String> = facts.fileDependencies.distinct().map {
        "$projectPath $it has a files() or fileTree() dependency, which no check here can see inside"
    } + facts.prebuilt.distinct().map {
        "$projectPath ${it.configuration} publishes ${it.file}, a prebuilt file no check here can see inside"
    }
}
