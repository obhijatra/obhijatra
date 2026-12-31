// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import java.io.File

/**
 * Where this build sits in the repository, found from the gates' own build (android/build-logic).
 *
 * Plain English: forbidden-API grants and exported-component rows are keyed by a module's folder from the
 * repository root ("android/app", "spikes/s-18-1/app"), so two builds that both have an `:app` project can never
 * share each other's grants or rows. The root is the folder two levels above the one included build at
 * android/build-logic, and only if it holds the protected .github/CODEOWNERS file.
 */
object Repository {
    const val BUILD_LOGIC = "android/build-logic"
    const val EXPORTED_COMPONENTS = "docs/security/exported-components.md"
    private const val MARKER = ".github/CODEOWNERS"

    /** The repository root: two folders above the one included build at android/build-logic, if it holds MARKER. */
    fun root(includedBuildDirs: List<File>): File? = includedBuildDirs.map { it.canonicalFile }
        .filter { it.invariantSeparatorsPath.endsWith("/$BUILD_LOGIC") }
        .singleOrNull()?.parentFile?.parentFile
        ?.takeIf { File(it, MARKER).isFile }

    /** A module's folder from the repository root ("android/app"), or null if it is outside the repository. */
    fun moduleId(root: File?, projectDir: File): String? = root
        ?.let { projectDir.canonicalFile.relativeToOrNull(it.canonicalFile) }
        ?.invariantSeparatorsPath?.takeIf { it.isNotEmpty() && !it.startsWith("..") }
}
