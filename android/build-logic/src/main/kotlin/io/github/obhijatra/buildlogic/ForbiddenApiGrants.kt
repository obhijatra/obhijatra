// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

/**
 * Permission for one module to use the APIs of one forbidden-API rule (IC-114: "outside named modules"; build plan
 * 2.7).
 *
 * [module] is the module's folder from the repository root, for example "android/core/network". Without a
 * [detail], the grant covers every finding of [rule] in that module except native-library loads. A [detail] names
 * one native library ("loadLibrary:sqlcipher"): it is the only way a `loadLibrary` call is ever allowed, and it
 * allows that library only. [why] is the one-line reason shown in the gate's report.
 */
data class Grant(val module: String, val rule: ApiRule, val detail: String? = null, val why: String) {
    /**
     * The form a scan task receives as input: "RULE<TAB>detail-or-*<TAB>why". The module is left out, because each
     * task receives only its own module's grants.
     */
    fun line(): String = listOf(rule.name, detail ?: ANY_DETAIL, why).joinToString("\t")

    companion object {
        private const val ANY_DETAIL = "*"

        /** The inverse of [line], for a task whose module is [module]; IllegalArgumentException if unreadable. */
        fun parse(line: String, module: String): Grant {
            val cells = line.split('\t', limit = 3)
            require(cells.size == 3) { "unreadable forbidden-API grant line (expected RULE<TAB>detail<TAB>why): $line" }
            val rule = ApiRule.entries.firstOrNull { it.name == cells[0] }
                ?: throw IllegalArgumentException("unknown forbidden-API rule '${cells[0]}' in the grant line: $line")
            return Grant(module, rule, cells[1].takeUnless { it == ANY_DETAIL }, cells[2])
        }
    }
}

/**
 * The forbidden-API grants for every build in the repository. They are a Kotlin constant in build-logic, a
 * protected path, so they need no file location and no parser, and the compiler checks every rule name. A spike
 * build that uses these gates gets the very same grants, keyed by module folder, so none can leak between builds
 * that share a project path such as `:app`.
 */
object ForbiddenApiGrants {
    /**
     * Every grant. Empty on purpose. Each grant is added in the protected pull request that creates its module,
     * never before the module exists: android/core/network (NET) and android/live/host (NET), the two modules build
     * plan 2.7 names; and loadLibrary:sqlcipher (CODELOAD) with step 8. Build plan 2.7 lets the two named modules
     * use everything it lists, but their grants stay narrower (NET only) until a later step justifies more.
     *
     * Before the first grant is added, the same pull request must add a check that every source folder of a granted
     * module lies inside that module's folder (critique 0.8).
     */
    val ALL: List<Grant> = emptyList()

    /** The only detail a grant may have: one native library, named with letters, digits, '_', '.' or '-'. */
    internal val LIBRARY_DETAIL = Regex("loadLibrary:[A-Za-z0-9_.-]+")

    /**
     * Problems with [grants] for the build whose root project folder is [buildFolder] ("android"), whose project
     * folders are [modules] ("android/app", ...). Empty means the grants are fine. It finds:
     * - a stale grant: its module lies in this build's folder but is no project of this build (so a grant cannot be
     *   added before its module exists); grants for other builds' folders are left alone;
     * - a bad detail: anything but loadLibrary:<library name>, or a library named by a rule other than CODELOAD;
     * - a duplicate: a second grant with the same module, rule and detail;
     * - no reason: an empty [Grant.why], or one that is not a single line.
     */
    fun problems(grants: List<Grant>, buildFolder: String, modules: Set<String>): List<String> {
        val problems = mutableListOf<String>()
        val seen = mutableSetOf<Triple<String, ApiRule, String?>>()
        for (grant in grants) {
            val name = "forbidden-API grant ${grant.module} ${grant.rule} ${grant.detail ?: "*"}"
            val inThisBuild = buildFolder.isNotEmpty() &&
                (grant.module == buildFolder || grant.module.startsWith("$buildFolder/"))
            if (inThisBuild && grant.module !in modules) {
                problems += "$name: no project of this build is in that folder; add a grant only in the pull " +
                    "request that creates its module"
            }
            val detail = grant.detail
            if (detail != null && !LIBRARY_DETAIL.matches(detail)) {
                problems += "$name: a detail must be loadLibrary:<library name> (letters, digits, '_', '.', '-')"
            }
            if (detail != null && grant.rule != ApiRule.CODELOAD) {
                problems += "$name: only a CODELOAD grant may name a library"
            }
            if (!seen.add(Triple(grant.module, grant.rule, detail))) {
                problems += "$name is listed more than once"
            }
            if (grant.why.isBlank()) {
                problems += "$name gives no reason (why is empty)"
            } else if (grant.why.any { it == '\n' || it == '\r' }) {
                problems += "$name: the reason (why) must be a single line"
            }
        }
        return problems
    }
}
