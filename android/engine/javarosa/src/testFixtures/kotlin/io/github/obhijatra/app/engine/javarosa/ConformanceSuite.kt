// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.FormException
import io.github.obhijatra.app.engine.api.FormFiles
import io.github.obhijatra.app.engine.api.FormSource
import java.io.File
import java.io.StringReader
import java.util.TimeZone

/** An object of a case file. Asking for a key that is written wrongly there must not go by unseen, so all are known. */
internal class Json(private val members: Map<String, Any?>, known: Set<String>) {
    init {
        val unknown = members.keys - known
        require(unknown.isEmpty()) { "the case file has $unknown, which this runner does not know" }
    }

    fun has(key: String): Boolean = key in members

    fun any(key: String): Any? = members[key]

    fun text(key: String): String? = members[key] as String?

    fun flag(key: String): Boolean? = members[key]?.toString()?.toBooleanStrict()

    fun texts(key: String): List<String>? = (members[key] as List<*>?)?.map { it as String }

    @Suppress("UNCHECKED_CAST")
    fun map(key: String): Map<String, Any?> = (members[key] as Map<String, Any?>?).orEmpty()

    companion object {
        @Suppress("UNCHECKED_CAST")
        fun read(text: String): Map<String, Any?> = JsonReader(StringReader(text)).all() as Map<String, Any?>
    }
}

/** The shared form tests of this repository: conformance/README.md describes the format. */
class ConformanceSuite(private val folder: File) {
    val hasCases: Boolean = File(folder, "cases").isDirectory

    class Case internal constructor(val title: String, internal val file: Json, internal val case: Json?)

    /** Those that hold on Android, and a refusal for each form that must not open. */
    fun cases(): List<Case> = File(folder, "cases").listFiles { f -> f.name.endsWith(".json") }
        .orEmpty()
        .sortedBy(File::getName)
        .flatMap { file ->
            val json = Json(Json.read(file.readText()), FILE_KEYS)
            val name = file.name.removeSuffix(".json")
            val refused = json.has("refused") && holdsHere(json.map("refused")["only"])
            val refusals = if (refused) listOf(Case("$name: is refused", json, null)) else emptyList()
            refusals +
                casesIn(json).filter { holdsHere(it.any("only")) }.map { Case("$name: ${it.text("name")}", json, it) }
        }

    /** Throws an AssertionError if the engine does not do what the case says. */
    suspend fun check(case: Case) {
        // The cases give times of day, and all of them mean the same place.
        val zone = TimeZone.getDefault()
        TimeZone.setDefault(TimeZone.getTimeZone("Asia/Dhaka"))
        try {
            if (case.case == null) mustRefuse(case.file) else run(case.file, case.case)
        } finally {
            TimeZone.setDefault(zone)
        }
    }

    private suspend fun run(file: Json, case: Json) {
        val start = case.map("start")
        val source = FormSource(form(file), files(file), start["lastSaved"] as String?)
        @Suppress("UNCHECKED_CAST")
        ConformanceRun(JavaRosaFormEngine().load(source), start).run(case.any("steps") as List<Map<String, Any?>>)
    }

    private suspend fun mustRefuse(file: Json) {
        val expected = file.map("refused")
        val refusal = try {
            JavaRosaFormEngine().load(FormSource(form(file), files(file)))
            null
        } catch (e: FormException) {
            e
        }
        if (refusal == null) throw AssertionError("the form was opened")
        if (refusal.code.key != expected["code"]) throw AssertionError("$refusal, not ${expected["code"]}")
        val mentions = expected["mentions"] as String? ?: return
        if (mentions !in refusal.details.values.joinToString("\n")) {
            throw AssertionError("$refusal does not mention $mentions")
        }
    }

    @Suppress("UNCHECKED_CAST")
    private fun casesIn(json: Json): List<Json> =
        (json.any("cases") as List<Map<String, Any?>>).map { Json(it, CASE_KEYS) }

    private fun holdsHere(only: Any?): Boolean = only == null || (only as List<*>).contains("android")

    private fun form(json: Json): ByteArray = File(folder, "forms/${json.text("form")}").readBytes()

    /** The one with the most in it. */
    fun largestForm(): ByteArray = File(folder, "forms").walk().filter { it.extension == "xml" }.maxBy(File::length)
        .readBytes()

    private fun files(json: Json): FormFiles {
        val files = json.map("files").mapValues { (_, name) -> File(folder, "lists/$name") }
        return FormFiles { name -> files[name]?.inputStream() }
    }

    companion object {
        private val FILE_KEYS = setOf("form", "files", "refused", "cases")
        private val CASE_KEYS = setOf("name", "only", "start", "steps")

        /** The variable names a folder with newer cases than this branch has. Then they must be there. */
        val fromVariable: String? = System.getenv("OBHIJATRA_CONFORMANCE")?.ifEmpty { null }

        fun find(): ConformanceSuite = ConformanceSuite(fromVariable?.let(::File) ?: inRepository())

        private fun inRepository(): File = generateSequence(File("").absoluteFile, File::getParentFile)
            .firstOrNull { File(it, "ENGINE-TOUCHPOINTS.md").isFile }
            ?.let { File(it, "conformance") }
            ?: error("Run the tests inside the repository.")
    }
}
