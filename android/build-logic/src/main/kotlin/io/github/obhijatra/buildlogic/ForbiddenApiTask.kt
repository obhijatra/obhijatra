// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import java.io.File
import java.io.IOException
import java.util.zip.ZipFile
import org.gradle.api.DefaultTask
import org.gradle.api.file.ConfigurableFileCollection
import org.gradle.api.file.Directory
import org.gradle.api.file.DirectoryProperty
import org.gradle.api.file.RegularFile
import org.gradle.api.file.RegularFileProperty
import org.gradle.api.provider.ListProperty
import org.gradle.api.provider.Property
import org.gradle.api.tasks.CacheableTask
import org.gradle.api.tasks.Input
import org.gradle.api.tasks.InputFiles
import org.gradle.api.tasks.Internal
import org.gradle.api.tasks.OutputFile
import org.gradle.api.tasks.PathSensitive
import org.gradle.api.tasks.PathSensitivity
import org.gradle.api.tasks.TaskAction

/**
 * The gate against forbidden calls, for one build variant of an Android module or one source set of a plain one.
 *
 * It reads every class that the module itself compiles, never a library, and refuses what ApiBans lists and
 * ForbiddenApiGrants does not allow, and a grant that nothing uses (OBHIJATRA_FORBIDDEN_API). What cannot be read, or
 * no class at all, is a gap (OBHIJATRA_GATE_COVERAGE). The report is written in either case.
 */
@CacheableTask
abstract class ForbiddenApiTask : DefaultTask() {
    /** The variant's own classes, as the Android Gradle Plugin hands them over: jars and folders. */
    @get:InputFiles
    @get:PathSensitive(PathSensitivity.RELATIVE)
    abstract val jars: ListProperty<RegularFile>

    @get:InputFiles
    @get:PathSensitive(PathSensitivity.RELATIVE)
    abstract val dirs: ListProperty<Directory>

    /** Of a plain module: everything the source set gives, resources too. */
    @get:InputFiles
    @get:PathSensitive(PathSensitivity.RELATIVE)
    abstract val classesDirs: ConfigurableFileCollection

    /** The module's folder from the top of the repository ("android/app"), or "" if nobody knows it. */
    @get:Input
    abstract val module: Property<String>

    @get:Input
    abstract val variantName: Property<String>

    /** Grant.line() of each grant of this module. */
    @get:Input
    abstract val grants: ListProperty<String>

    /** The folders with the source files of a module that has a grant; none for the others. */
    @get:InputFiles
    @get:PathSensitive(PathSensitivity.RELATIVE)
    abstract val sources: ConfigurableFileCollection

    /** The folder in which they have to be. No input: another one alone does not change what is found. */
    @get:Internal
    abstract val folder: DirectoryProperty

    /** Gaps that were found while the build was put together. */
    @get:Input
    abstract val problems: ListProperty<String>

    /** True if there is Kotlin or Java to compile, so that finding no class is a gap. */
    @get:Input
    abstract val expectClasses: Property<Boolean>

    /** True if src/main is part of this, so that every grant for it has to be used. */
    @get:Input
    abstract val readsMain: Property<Boolean>

    @get:OutputFile
    abstract val report: RegularFileProperty

    init {
        // Only Android has them.
        jars.convention(emptyList())
        dirs.convention(emptyList())
    }

    @TaskAction
    fun scan() {
        val where = module.get()
        val variant = variantName.get()
        val reading = ClassReading()
        (jars.get().map { it.asFile } + dirs.get().map { it.asFile } + classesDirs.files).forEach(reading::read)

        val allowed = grants.get().map(Grant::parse)
        val findings = reading.findings.distinct().sortedBy { it.text() }
        val refused = findings.filter { finding -> allowed.none { it.allows(finding) } }
        val unused = allowed.filter { grant -> readsMain.get() && grant.isInMain && findings.none(grant::allows) }
        val hidden = ForbiddenApiGrants.hidden(folder.get().asFile, sources.asFileTree.files, allowed)
        val gaps = (problems.get() + hidden + reading.problems).toMutableList()
        if (reading.classes.isEmpty() && expectClasses.get()) {
            gaps += "$where has Kotlin or Java, but no compiled class was there for $variant"
        }
        val failure = Gates.failure(
            name,
            where,
            gaps,
            listOf(
                "${ForbiddenApi.CODE}: $where ($variant) uses what only a few reviewed places may use. Do without " +
                    "it, or have a grant reviewed (build-logic, ForbiddenApiGrants.kt; the reasons are in " +
                    "android/docs/decisions/06-what-the-build-refuses.md):" to refused.map { it.text() },
                "${ForbiddenApi.CODE}: these grants are used no more; take them out of ForbiddenApiGrants.kt:" to
                    unused.map { "${it.api} in ${it.where}" }
            )
        )

        val summary = "${reading.classes.size} classes of variant $variant"
        writeReport(report, "$name ${verdict(failure)} in $where: $summary", failure) {
            appendLine("Findings (${findings.size}):")
            for (finding in findings) {
                val grant = allowed.firstOrNull { it.allows(finding) }
                appendLine("  - ${finding.text()}" + (grant?.let { " (allowed: ${it.why})" } ?: ""))
            }
            gaps(gaps)
            appendLine("Classes read:")
            reading.classes.forEach { appendLine("  $it") }
        }
    }

    private class ClassReading {
        val findings = mutableListOf<Finding>()
        val problems = mutableListOf<String>()
        val classes = sortedSetOf<String>()

        fun read(root: File) {
            when {
                root.isDirectory -> root.walkTopDown().onFail { file, error -> cannotRead(file.path, error) }
                    .filter { it.isFile }.forEach(::readFile)

                root.isFile && root.extension == "jar" -> readJar(root)

                // A folder that was never made, for example because there is no Java: nothing to read.
                root.exists() -> problems += "$root is neither a folder nor a jar of classes"
            }
        }

        private fun readFile(file: File) {
            when (file.extension.lowercase()) {
                "class" -> readClass(file.path, file.readBytes())
                "jar", "dex" -> problems += "$file holds code that cannot be read here"
            }
        }

        private fun readJar(jar: File) = try {
            ZipFile(jar).use { zip ->
                zip.entries().asSequence().filter { it.name.endsWith(".class", ignoreCase = true) }
                    .forEach { readClass("$jar!/${it.name}", zip.getInputStream(it).readBytes()) }
            }
        } catch (error: IOException) {
            cannotRead(jar.path, error)
        }

        private fun readClass(place: String, bytes: ByteArray) = try {
            classes += ForbiddenApi.className(bytes)
            findings += ForbiddenApi.scan(bytes)
        } catch (error: UnreadableClassException) {
            cannotRead(place, error)
        }

        private fun cannotRead(place: String, error: Exception) {
            problems += "$place cannot be read (${error.message})"
        }
    }
}
