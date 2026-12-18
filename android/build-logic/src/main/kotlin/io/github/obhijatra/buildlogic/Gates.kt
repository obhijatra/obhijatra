// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import org.gradle.api.GradleException

/** The supply-chain gates: their task names, reports and failure messages, kept apart from Gradle for the tests. */
object Gates {
    const val GOOGLE_FREE = "googleFreeGate"
    const val BOUNCY_CASTLE = "bouncyCastleGate"
    const val ENGINE_BOUNDARY = "engineBoundaryGate"
    const val JAVAROSA_PIN = "javaRosaPin"

    /** Task name to report file name (under build/reports/obhijatra). */
    val REPORTS = linkedMapOf(
        GOOGLE_FREE to "google-free-gate.txt",
        BOUNCY_CASTLE to "bouncy-castle-gate.txt",
        ENGINE_BOUNDARY to "engine-boundary-gate.txt",
        JAVAROSA_PIN to "javarosa-pin.txt"
    )

    val DESCRIPTIONS = mapOf(
        GOOGLE_FREE to "Fails if a banned Google library (Play services, Firebase, ML Kit, Material Components, " +
            "Play or Google transport) is on any compile, runtime, test or desugaring classpath.",
        BOUNCY_CASTLE to "Fails if any Bouncy Castle artefact other than the jdk18on family is on a classpath read.",
        ENGINE_BOUNDARY to "Fails if a project other than :engine:javarosa compiles against, asks for or excludes " +
            "JavaRosa (or excludes with no group), or if a files() jar or prebuilt file can reach the app.",
        JAVAROSA_PIN to "Fails unless JavaRosa is pinned with strictly() and ships at exactly that version " +
            "everywhere: never forced, chosen by a rule, swapped or dropped."
    )

    /** The problems a gate finds, grouped under the named error each group fails with; all empty means pass. */
    fun findings(
        gate: String,
        projectPath: String,
        facts: Facts,
        askedJavaRosa: String?,
        allowedJavaRosa: List<String>
    ): List<Pair<String, List<String>>> = when (gate) {
        GOOGLE_FREE -> listOf(
            "Google-free gate FAILED: these libraries are not allowed inside Obhijatra (CLAUDE.md, ADR-18):" to
                GoogleFree.problems(facts)
        )

        BOUNCY_CASTLE -> listOf(
            "${BouncyCastle.CODE}: only the Bouncy Castle jdk18on family may be used (ADR-18 D6.3):" to
                BouncyCastle.problems(facts)
        )

        ENGINE_BOUNDARY -> listOf(
            "${EngineBoundary.CODE}: only ${EngineBoundary.ENGINE_PROJECT} may use JavaRosa (ADR-18 D2.2, IC-169):" to
                EngineBoundary.problems(projectPath, facts),
            "${EngineBoundary.FILE_CODE}: files() and fileTree() dependencies are not allowed:" to
                EngineBoundary.fileProblems(projectPath, facts)
        )

        JAVAROSA_PIN -> listOf(
            "${JavaRosaPin.CODE}: JavaRosa must be pinned with strictly() and ship at exactly that version (CF-07):" to
                JavaRosaPin.problems(projectPath, facts, askedJavaRosa, allowedJavaRosa)
        )

        else -> throw GradleException("Obhijatra gates: unknown gate '$gate'")
    }

    /** The failure message, or null when the gate passes. Coverage gaps fail every gate first. */
    fun failure(
        gate: String,
        projectPath: String,
        gaps: List<String>,
        findings: List<Pair<String, List<String>>>
    ): String? {
        if (gaps.isNotEmpty()) {
            return "${Coverage.CODE}: $gate cannot see everything in $projectPath:\n" +
                gaps.joinToString("\n") { "  - $it" }
        }
        val failing = findings.filter { it.second.isNotEmpty() }
        if (failing.isEmpty()) return null
        return failing.joinToString("\n") { (title, items) -> title + "\n" + items.joinToString("\n") { "  - $it" } }
    }

    /** The pass report: every classpath inspected (empty ones too), with its library count. */
    fun report(gate: String, projectPath: String, facts: Facts): String = buildString {
        appendLine("$gate passed in $projectPath: ${facts.inspected.size} classpaths inspected.")
        for (name in facts.inspected.distinct()) {
            appendLine("  $name: ${facts.components.count { it.configuration == name }} libraries")
        }
    }
}
