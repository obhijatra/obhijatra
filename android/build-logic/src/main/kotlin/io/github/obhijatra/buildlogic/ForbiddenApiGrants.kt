// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import java.io.File

/**
 * One refused API that one place of our code may use.
 *
 * [where] is a source file, as a path from the top of the repository, or the folder of a module that exists for
 * nothing else. [api] is written as the report names it. A library that is not part of Java or Android can be granted
 * as a whole ("okhttp3.**"). [why] is one line for people.
 */
data class Grant(val where: String, val api: String, val why: String) {
    val isFile: Boolean get() = where.endsWith(".kt") || where.endsWith(".java")

    /** True if all scans of the module have to meet it: other source folders than main are in some builds only. */
    val isInMain: Boolean get() = !isFile || "/src/main/" in where

    fun allows(finding: Finding): Boolean {
        val isFromThere = !isFile || finding.sourcePath?.let { where.endsWith("/$it") } == true
        val isMeant = finding.api == api || (api.endsWith(ANY) && finding.api.startsWith(api.removeSuffix("**")))
        return isFromThere && isMeant && !finding.api.endsWith(UNKNOWN)
    }

    /** Which of [modules] (folders from the top of the repository) it belongs to, or null. */
    fun moduleIn(modules: Collection<String>): String? =
        modules.filter { where == it || where.startsWith("$it/") }.maxByOrNull { it.length }

    /** What is wrong with it as such. [isThere] tells whether a path from the top of the repository exists. */
    fun problems(modules: Collection<String>, isThere: (String) -> Boolean): List<String> = buildList {
        val module = moduleIn(modules)
        when {
            module == null -> add("is for no module of this build")
            !isFile && where != module -> add("names neither a module nor a source file")
            isFile && !isThere(where) -> add("is for a file that does not exist")
        }
        if ('*' in api.removeSuffix(ANY)) add("may have a wildcard only at the end, as in okhttp3.**")
        if (api.endsWith(ANY) && platform.any { api.startsWith(it) }) add("has to name each part of Java or Android")
        if (api.endsWith(UNKNOWN)) add("cannot allow a library that nobody can name")
        if (why.isBlank() || why.any { it == '\n' || it == '\t' }) add("has to say why, in one line")
    }.map { "the grant of $api to $where $it" }

    fun line(): String = listOf(where, api, why).joinToString("\t")

    companion object {
        private const val ANY = ".**"
        private const val UNKNOWN = "(?)"
        private val platform = listOf("java.", "javax.", "android.", "dalvik.", "kotlin.")

        fun parse(line: String): Grant = line.split('\t').let { (where, api, why) -> Grant(where, api, why) }
    }
}

/**
 * Every use of a refused API that is allowed. This file is a protected path, and a grant that nothing uses fails the
 * build, so the list always says exactly what the app does.
 */
object ForbiddenApiGrants {
    private const val NETWORK = "android/core/network/src/main/kotlin/io/github/obhijatra/app/core/network"
    private const val PHONE = "android/sync/android/src/main/kotlin/io/github/obhijatra/app/sync/android"

    val ALL: List<Grant> = listOf(
        Grant(
            "android/core/network",
            "okhttp3.**",
            "Speaks to the organisation's server; the module is there for nothing else."
        ),
        Grant(
            "$NETWORK/OkHttpHttp.kt",
            "javax.net.ssl.SSLPeerUnverifiedException",
            "Tells a refused certificate from a line that broke."
        ),
        Grant(
            "$PHONE/AndroidNetwork.kt",
            "android.net.Network.getAllByName",
            "Finds out whether the server is in the network around the phone, for which Android 17 wants a permission."
        ),
        Grant("$PHONE/AndroidNetwork.kt", "java.net.InetAddress", "The addresses that this gives; connects to none."),
        Grant("$PHONE/AndroidNetwork.kt", "java.net.Inet4Address", "Tells IPv4 addresses from those of IPv6."),
        Grant(
            "$PHONE/SqlCipherDatabases.kt",
            "java.lang.System.loadLibrary(sqlcipher)",
            "SQLCipher, the encrypted database, is a native library."
        )
    )

    /** What is wrong with the list, for the module with this folder, or for none ("") the grants without a module. */
    fun problems(module: String, modules: Collection<String>, isThere: (String) -> Boolean): List<String> {
        val own = ALL.filter { it.moduleIn(modules).orEmpty() == module }
        return own.flatMap { it.problems(modules, isThere) } +
            own.groupBy { it.where to it.api }.filterValues { it.size > 1 }.keys
                .map { (where, api) -> "the grant of $api to $where is there twice" }
    }

    /**
     * What is wrong with the [sources] of the module in [folder], which has these [grants]. All that is compiled with a
     * module may use its grants, so it has to be where its reviewers look: in the folder, and not only as a link. And a
     * compiled class tells the name of its source file but not where that is, so the name has to be there once.
     */
    fun hidden(folder: File, sources: Collection<File>, grants: List<Grant>): List<String> {
        val outside = sources.map { it.canonicalFile }.filterNot { it.startsWith(folder.canonicalFile) }
        val names = grants.filter { it.isFile }.map { it.where.substringAfterLast('/') }.distinct()
        val twice = names.map { name -> sources.filter { it.name == name } }.filter { it.size > 1 }
        return outside.sorted().map { "the module has a grant, but compiles code from outside its folder: $it" } +
            twice.map { "a grant for one of these would count for all, so give them different names: ${it.sorted()}" }
    }
}
