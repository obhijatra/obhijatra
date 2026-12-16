// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import org.gradle.api.GradleException
import org.gradle.api.artifacts.component.ModuleComponentIdentifier
import org.gradle.api.artifacts.result.ResolvedComponentResult
import org.gradle.api.artifacts.result.ResolvedDependencyResult
import org.gradle.api.artifacts.result.UnresolvedDependencyResult

/** The rules of the Google-free gate, kept apart from Gradle tasks so the unit tests can call them. */
object GoogleFree {
    /** Library groups that must never ship inside the app (a group and all groups below it). */
    val BANNED_GROUPS = listOf(
        "com.google.android.gms", // Google Play services
        "com.google.firebase", // Firebase
        "com.google.mlkit", // ML Kit
        "com.google.android.material", // Material Components (the app uses Compose Material 3)
        "com.google.android.play", // Play Core, Play Integrity and other Play libraries
        "com.google.android.datatransport", // Firebase's data-transport layer
    )

    /** Gradle plugins that add Google services to an app. */
    val BANNED_PLUGIN_IDS = listOf(
        "com.google.gms.google-services",
        "com.google.firebase.crashlytics",
        "com.google.android.gms.oss-licenses-plugin",
        "com.google.firebase.appdistribution",
        "com.google.firebase.firebase-perf",
    )

    fun isBanned(group: String): Boolean = BANNED_GROUPS.any { group == it || group.startsWith("$it.") }

    /**
     * Every library (group:name:version) in a resolved dependency graph, walking the whole graph
     * from its root. Version constraints are skipped (they add nothing to the app). A library that
     * cannot be resolved stops the gate, because the gate must never pass on a graph it cannot see.
     */
    fun moduleIds(root: ResolvedComponentResult): List<String> {
        val found = sortedSetOf<String>()
        val seen = mutableSetOf(root.id)
        val queue = ArrayDeque(listOf(root))
        while (queue.isNotEmpty()) {
            val component = queue.removeFirst()
            for (dependency in component.dependencies) {
                if (dependency.isConstraint) continue
                when (dependency) {
                    is UnresolvedDependencyResult -> throw GradleException(
                        "Google-free gate: cannot resolve ${dependency.attempted.displayName}: " +
                            "${dependency.failure.message}",
                    )
                    is ResolvedDependencyResult -> {
                        val selected = dependency.selected
                        val id = selected.id
                        if (id is ModuleComponentIdentifier) found += "${id.group}:${id.module}:${id.version}"
                        if (seen.add(id)) queue.addLast(selected)
                    }
                }
            }
        }
        return found.toList()
    }

    /** The entries ("configuration group:name:version") that break the rule; empty means pass. */
    fun violations(entries: List<String>): List<String> = entries.filter { entry ->
        val coordinate = entry.substringAfter(' ')
        isBanned(coordinate.substringBefore(':'))
    }
}
