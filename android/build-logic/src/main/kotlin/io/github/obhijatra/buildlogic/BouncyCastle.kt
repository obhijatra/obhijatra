// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import org.gradle.api.GradleException
import org.gradle.api.artifacts.Configuration
import org.gradle.api.artifacts.component.ModuleComponentSelector

/**
 * One copy of Bouncy Castle, the cryptography library (ADR-18 D6.3, E-C7). JavaRosa uses `bcprov-jdk18on`;
 * other libraries (for example kage, step 7) ask for older names of the same code, such as
 * `bcprov-jdk15to18`. Every classpath moves those to the matching `jdk18on` artefact at the version asked
 * for, and Gradle's normal conflict resolution then keeps the highest. The gate refuses any other Bouncy
 * Castle artefact, and anything in the old `bouncycastle` group.
 */
object BouncyCastle {
    const val CODE = "OBHIJATRA_BOUNCY_CASTLE"
    const val GROUP = "org.bouncycastle"

    /** The group of very old Bouncy Castle releases (versions such as 138); refused, never moved. */
    const val LEGACY_GROUP = "bouncycastle"

    private val OLD = Regex("(bcprov|bcpkix|bcutil|bcpg|bctls|bcmail|bcjmail)-(jdk15on|jdk15to18|jdk14|jdk15|jdk16)")

    /** The jdk18on family, and its bill of materials (a version list with no code). */
    private val ALLOWED = Regex("bc(prov|pkix|util|pg|tls|mail|jmail)-jdk18on|bc-jdk18on-bom")

    /** The jdk18on coordinate an older Bouncy Castle artefact moves to, or null if it is not one. */
    fun replacement(group: String, module: String, version: String): String? {
        if (group != GROUP) return null
        val match = OLD.matchEntire(module) ?: return null
        if (version.isEmpty()) {
            throw GradleException("$CODE: cannot move $group:$module to jdk18on, because no version was asked for")
        }
        return "$GROUP:${match.groupValues[1]}-jdk18on:$version"
    }

    /** Adds the move to one configuration; called as each classpath is created, before it can resolve. */
    fun substituteIn(configuration: Configuration) {
        configuration.resolutionStrategy.dependencySubstitution.all {
            val asked = requested
            if (asked is ModuleComponentSelector) {
                val version = with(asked.versionConstraint) {
                    strictVersion.ifEmpty { requiredVersion }.ifEmpty { preferredVersion }
                }
                replacement(asked.group, asked.module, version)?.let {
                    useTarget(it, "Obhijatra ships one Bouncy Castle, the jdk18on family (ADR-18 D6.3)")
                }
            }
        }
    }

    fun problems(facts: Facts): List<String> = facts.components
        .filter { (it.group == GROUP && !ALLOWED.matches(it.name)) || it.group == LEGACY_GROUP }
        .map { "${it.configuration} ${it.coordinate}" }
        .distinct()
}
