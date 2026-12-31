// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.core.text.composed
import io.github.obhijatra.app.engine.api.FormErrorCode
import io.github.obhijatra.app.engine.api.FormException
import io.github.obhijatra.app.engine.api.FormFiles
import io.github.obhijatra.app.engine.api.FormSource
import java.io.File
import java.io.StringReader
import java.time.ZoneId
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
        // The cases give times of day. Unless one says otherwise, they mean the same place.
        val zone = TimeZone.getDefault()
        TimeZone.setDefault(zoneOf(case))
        try {
            if (case.case == null) mustRefuse(case.file) else run(case.file, case.case)
        } finally {
            TimeZone.setDefault(zone)
        }
    }

    private fun zoneOf(case: Case): TimeZone {
        val name = case.case?.map("start")?.get("zone") as String? ?: "Asia/Dhaka"
        // For a name that it does not know, `TimeZone.getTimeZone` gives Greenwich without a word.
        return TimeZone.getTimeZone(ZoneId.of(name))
    }

    private suspend fun run(file: Json, case: Json) {
        val start = case.map("start")
        val run = ConformanceRun(start) { newer ->
            JavaRosaFormEngine().load(FormSource(form(file), files(file, newer), start["lastSaved"] as String?))
        }
        @Suppress("UNCHECKED_CAST")
        run.run(case.any("steps") as List<Map<String, Any?>>)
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
        if (mentions !in sentenceOf(refusal)) {
            throw AssertionError("$refusal does not mention $mentions")
        }
    }

    /** The cases quote the browser app's sentences for developers. Here they are made of the same details. */
    private fun sentenceOf(refusal: FormException): String {
        val details = refusal.details
        if (refusal.code != FormErrorCode.FORM_PATTERN) return details.values.joinToString("\n")
        return "\"${details["field"]}\" has a pattern that does not work in the browser: ${details["pattern"]}"
    }

    @Suppress("UNCHECKED_CAST")
    private fun casesIn(json: Json): List<Json> =
        (json.any("cases") as List<Map<String, Any?>>).map { Json(it, CASE_KEYS) }

    private fun holdsHere(only: Any?): Boolean = only == null || (only as List<*>).contains("android")

    private fun form(json: Json): ByteArray = kept(File(folder, "forms/${json.text("form")}"))

    /** A form or a list as phones get it: in the form in which the server keeps text. */
    private fun kept(file: File): ByteArray = composed(file.readText()).toByteArray()

    /** The one with the most in it. */
    fun largestForm(): ByteArray = File(folder, "forms").walk().filter { it.extension == "xml" }.maxBy(File::length)
        .readBytes()

    private fun files(json: Json, newer: Map<String, Any?> = emptyMap()): FormFiles {
        val files = (json.map("files") + newer).mapValues { (_, name) -> File(folder, "lists/$name") }
        return FormFiles { name -> files[name]?.let(::kept)?.inputStream() }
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
