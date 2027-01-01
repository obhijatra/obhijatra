// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import java.io.File

/** Where this build is in the repository. Grants and the lists in docs/security name modules by their folders. */
object Repository {
    const val BUILD_LOGIC = "android/build-logic"
    private const val MARKER = ".github/CODEOWNERS"

    /** The top of the repository: two folders above the one included build with the gates, if it looks like it. */
    fun root(includedBuilds: List<File>): File? = includedBuilds.map { it.canonicalFile }
        .filter { it.invariantSeparatorsPath.endsWith("/$BUILD_LOGIC") }
        .singleOrNull()?.parentFile?.parentFile
        ?.takeIf { File(it, MARKER).isFile }

    /** A folder as a path from the top of the repository ("android/app"), or null if it is not inside. */
    fun folder(root: File?, folder: File): String? = root
        ?.let { folder.canonicalFile.relativeToOrNull(it.canonicalFile) }
        ?.invariantSeparatorsPath?.takeIf { it.isNotEmpty() && !it.startsWith("..") }
}
