// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import java.io.File

/** Writes short Markdown notes that CI adds to the job summary (one file per note and version). */
internal object Evidence {
    val javaRosaVersion: String
        get() = System.getProperty("obhijatra.javarosa.expected") ?: error("Run the tests through Gradle.")

    fun write(name: String, lines: List<String>) {
        val folder = File(System.getProperty("obhijatra.reports.dir") ?: error("Run the tests through Gradle."))
        folder.mkdirs()
        File(folder, "engine-$name-javarosa-$javaRosaVersion.md").writeText(lines.joinToString("\n", postfix = "\n\n"))
    }
}
