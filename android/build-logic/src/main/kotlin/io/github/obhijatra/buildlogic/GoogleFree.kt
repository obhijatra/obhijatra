// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import org.gradle.api.artifacts.result.ResolvedComponentResult

/** The rules of the Google-free gate, kept apart from Gradle tasks so the unit tests can call them. */
object GoogleFree {
    /** Library groups that must never ship inside the app (a group and all groups below it). */
    val BANNED_GROUPS = listOf(
        "com.google.android.gms", // Google Play services
        "com.google.firebase", // Firebase
        "com.google.mlkit", // ML Kit
        "com.google.android.material", // Material Components (the app uses Compose Material 3)
        "com.google.android.play", // Play Core, Play Integrity and other Play libraries
        "com.google.android.datatransport" // Firebase's data-transport layer
    )

    /** Gradle plugins that add Google services to an app. */
    val BANNED_PLUGIN_IDS = listOf(
        "com.google.gms.google-services",
        "com.google.firebase.crashlytics",
        "com.google.android.gms.oss-licenses-plugin",
        "com.google.firebase.appdistribution",
        "com.google.firebase.firebase-perf"
    )

    fun isBanned(group: String): Boolean = BANNED_GROUPS.any { group == it || group.startsWith("$it.") }

    /**
     * Every library (group:name:version) in a resolved dependency graph, walking the whole graph from its
     * root (Facts.ofGraph). A library that cannot be resolved stops the gate, because the gate must never
     * pass on a graph it cannot see.
     */
    fun moduleIds(root: ResolvedComponentResult): List<String> =
        Facts.ofGraph("graph", root).components.map { it.coordinate }.distinct().sorted()

    /** The libraries on any inspected classpath that come from a banned group ("configuration coordinate"). */
    fun problems(facts: Facts): List<String> =
        violations(facts.components.map { "${it.configuration} ${it.coordinate}" }).distinct()

    /** The entries ("configuration group:name:version") that break the rule; empty means pass. */
    fun violations(entries: List<String>): List<String> = entries.filter { entry ->
        val coordinate = entry.substringAfter(' ')
        isBanned(coordinate.substringBefore(':'))
    }
}
