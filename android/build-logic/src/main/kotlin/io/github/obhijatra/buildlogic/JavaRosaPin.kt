// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

/**
 * The JavaRosa pin (CF-07). The expected version is -Pobhijatra.javarosa if given, otherwise the version
 * catalogue's `javarosa` entry, and it must be one of the catalogue's allowed versions.
 * - In `:engine:javarosa`, every direct dependency on ODK's libraries must use `strictly(<expected>)`
 *   (no range, no other preferred or rejected version), and the main compile and runtime classpaths must
 *   each have one.
 * - In every project, every ODK library on any classpath must resolve to exactly the expected version,
 *   chosen neither by `force` nor by a resolution rule, and no request for one may be swapped for another
 *   library. Every runtime classpath that holds `:engine:javarosa` must also hold JavaRosa at that version, so
 *   no exclusion, non-transitive dependency or variant choice can drop it. So no other module can change the
 *   JavaRosa that ships, even without naming it.
 */
object JavaRosaPin {
    const val CODE = "OBHIJATRA_JAVAROSA_PIN"

    private val NOT_EXACT = Regex("""[\[\](),+*]|^latest\.""")
    private val MAIN_CLASSPATHS = listOf("compileClasspath", "runtimeClasspath")

    fun problems(projectPath: String, facts: Facts, asked: String?, allowed: List<String>): List<String> {
        val engine = projectPath == EngineBoundary.ENGINE_PROJECT
        val components = facts.components.filter { EngineBoundary.isOdk(it.group) }
        val edges = facts.edges.filter { EngineBoundary.isOdk(it.group) && !it.constraint }
        val swaps = facts.swaps.filter { EngineBoundary.isOdk(it.group) }
        val engineShips = facts.projects
            .filter { it.path == EngineBoundary.ENGINE_PROJECT && Classpaths.isRuntime(it.configuration) }
            .map { it.configuration }
            .distinct()
        val nothingToCheck = components.isEmpty() && edges.isEmpty() && swaps.isEmpty() && engineShips.isEmpty()
        if (!engine && nothingToCheck) return emptyList()

        val expected = asked ?: allowed.firstOrNull()
            ?: return listOf("the version catalogue has no allowed JavaRosa versions, so the pin cannot be checked")
        val problems = mutableListOf<String>()
        if (expected.isEmpty() || NOT_EXACT.containsMatchIn(expected)) {
            problems += "the expected version '$expected' is not one exact version"
        }
        if (expected !in allowed) problems += "the expected version $expected is not one of the allowed $allowed"
        if (engine) {
            MAIN_CLASSPATHS.filter { main -> edges.none { it.configuration == main } }.forEach {
                problems += "$projectPath $it has no direct dependency on ODK's libraries, so the pin cannot be checked"
            }
            for (edge in edges) {
                val where = "$projectPath ${edge.configuration} ${edge.group}:${edge.name}"
                val exact = listOf("", expected)
                problems += listOfNotNull(
                    "$where is not pinned with strictly(\"$expected\") (strictly: '${edge.strict}')"
                        .takeIf { edge.strict != expected },
                    "$where requires '${edge.required}', not $expected".takeIf { edge.required !in exact },
                    "$where prefers '${edge.preferred}', not $expected".takeIf { edge.preferred !in exact },
                    "$where rejects ${edge.rejected}; the pin must be exactly $expected"
                        .takeIf { edge.rejected.isNotEmpty() },
                    "$where resolved to ${edge.selected}, not $expected".takeIf { edge.selected != expected }
                )
            }
        }
        for (classpath in engineShips) {
            if (components.none { it.configuration == classpath && it.version == expected }) {
                problems += "$projectPath $classpath has ${EngineBoundary.ENGINE_PROJECT} but not JavaRosa at " +
                    "$expected (dropped by an exclusion, a non-transitive dependency or a variant choice)"
            }
        }
        for (swap in swaps) {
            problems += "$projectPath ${swap.configuration} asks for ${swap.group}:${swap.name} but gets " +
                "${swap.selected} instead (a substitution)"
        }
        for (component in components) {
            val where = "$projectPath ${component.configuration} ${component.coordinate}"
            if (component.version != expected) problems += "$where is not the pinned version $expected"
            if (component.forced) problems += "$where was forced"
            if (component.byRule) problems += "$where was chosen by a resolution rule"
        }
        return problems.distinct()
    }
}
