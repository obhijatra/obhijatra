// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** How narrow a grant is, and what is wrong with a careless one. */
class ForbiddenApiGrantsTest {
    private val modules = listOf("android", "android/app", "android/core/network", "android/sync/android")
    private val file = "android/app/src/main/java/io/x/Lines.kt"

    private fun finding(api: String, className: String = "io.x.Lines", source: String? = "Lines.kt") =
        Finding(ApiRule.NET, className, source, 1, api)

    @Test
    fun aGrantForAFileIsForAllThatIsInItAndForNothingElse() {
        val grant = Grant(file, "java.net.Socket", "Made up.")
        assertTrue(grant.allows(finding("java.net.Socket")))
        // The compiler makes further classes out of one file.
        assertTrue(grant.allows(finding("java.net.Socket", "io.x.Lines\$open\$1")))
        assertTrue(grant.allows(finding("java.net.Socket", "io.x.LinesKt")))

        assertFalse(grant.allows(finding("java.net.ServerSocket")))
        assertFalse(grant.allows(finding("java.net.Socket", source = "Other.kt")))
        assertFalse(grant.allows(finding("java.net.Socket", source = null)))
        // A file of the same name in another package, and one with a longer name.
        assertFalse(grant.allows(finding("java.net.Socket", "io.x.y.Lines")))
        assertFalse(grant.allows(finding("java.net.Socket", source = "MoreLines.kt")))
    }

    @Test
    fun aGrantForAModuleIsForAllItsClasses() {
        val grant = Grant("android/core/network", "okhttp3.**", "Made up.")
        assertTrue(grant.allows(finding("okhttp3.OkHttpClient")))
        assertTrue(grant.allows(finding("okhttp3.internal.tls.OkHostnameVerifier", source = null)))
        assertFalse(grant.allows(finding("okhttp3x.Client")))
        assertFalse(grant.allows(finding("java.net.Socket")))
    }

    @Test
    fun aNativeLibraryIsAllowedByItsNameOnly() {
        val library = Grant(file, "java.lang.System.loadLibrary(sqlcipher)", "Made up.")
        assertTrue(library.allows(finding("java.lang.System.loadLibrary(sqlcipher)")))
        assertFalse(library.allows(finding("java.lang.System.loadLibrary(crypto)")))
        // Whatever the list says: if only the running app knows the name, nobody has reviewed it.
        val unknown = "java.lang.System.loadLibrary(?)"
        assertFalse(Grant(file, unknown, "Made up.").allows(finding(unknown)))
        assertFalse(Grant(file, "java.lang.**", "Made up.").allows(finding(unknown)))
    }

    @Test
    fun carelessGrantsAreRefused() {
        fun problems(where: String = file, api: String = "java.net.Socket", why: String = "Made up.") =
            Grant(where, api, why).problems(modules) { it == file }

        assertEquals(emptyList<String>(), problems())
        assertEquals(emptyList<String>(), problems("android/core/network", "okhttp3.**"))
        val wrong = listOf(
            problems(where = "spikes/x") to "is for no module of this build",
            problems(where = "android/apple/src/main/java/A.kt") to "is for a file that does not exist",
            problems(where = "android/app/src/main/java/io/x") to "names neither a module nor a source file",
            problems(where = "android/app/src/main/java/io/x/Gone.kt") to "is for a file that does not exist",
            problems(api = "java.net.*") to "may have a wildcard only at the end, as in okhttp3.**",
            problems(api = "okhttp3.*.Call") to "may have a wildcard only at the end, as in okhttp3.**",
            problems(api = "java.net.**") to "has to name each part of Java or Android",
            problems(api = "android.webkit.**") to "has to name each part of Java or Android",
            problems(api = "java.lang.System.load(?)") to "cannot allow a library that nobody can name",
            problems(why = " ") to "has to say why, in one line",
            problems(why = "a\nb") to "has to say why, in one line"
        )
        for ((problem, message) in wrong) {
            assertEquals("$problem", 1, problem.size)
            assertTrue("$message: $problem", problem.single().endsWith(message))
        }
    }

    @Test
    fun aGrantBelongsToTheInnermostModule() {
        assertEquals("android/app", Grant(file, "x", "y").moduleIn(modules))
        assertEquals("android", Grant("android/other/A.kt", "x", "y").moduleIn(modules))
        assertEquals(null, Grant("android2/A.kt", "x", "y").moduleIn(modules))
    }

    @Test
    fun onlyGrantsForCodeInEveryBuildHaveToBeUsedInEveryBuild() {
        assertTrue(Grant(file, "x", "y").isInMain)
        assertTrue(Grant("android/core/network", "x", "y").isInMain)
        assertFalse(Grant("android/app/src/debug/java/io/x/Lines.kt", "x", "y").isInMain)
    }

    @Test
    fun aGrantGoesThroughATaskAsOneLine() {
        val grant = Grant(file, "java.net.Socket", "Made up, with words.")
        assertEquals(grant, Grant.parse(grant.line()))
    }

    @Test
    fun theReviewedGrantsAreInOrder() {
        val grants = ForbiddenApiGrants.ALL
        val here = grants.map { it.where.substringBefore("/src/") }.distinct()
        // Gradle runs these tests in android/build-logic.
        val problems = (here + "").flatMap { module ->
            ForbiddenApiGrants.problems(module, here) { File("../../$it").isFile }
        }
        assertEquals(emptyList<String>(), problems)
        // The app speaks to a server through one module and no other.
        val http = grants.filter { it.api.startsWith("okhttp3") || "Socket" in it.api || "URL" in it.api }
        assertEquals(setOf("android/core/network"), http.map { it.where.substringBefore("/src/") }.toSet())
    }
}
