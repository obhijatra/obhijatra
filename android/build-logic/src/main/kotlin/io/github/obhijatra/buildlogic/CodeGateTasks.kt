// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import java.io.File
import java.io.IOException
import java.util.zip.ZipFile
import org.gradle.api.DefaultTask
import org.gradle.api.GradleException
import org.gradle.api.file.ConfigurableFileCollection
import org.gradle.api.file.Directory
import org.gradle.api.file.RegularFile
import org.gradle.api.file.RegularFileProperty
import org.gradle.api.provider.ListProperty
import org.gradle.api.provider.Property
import org.gradle.api.tasks.Input
import org.gradle.api.tasks.InputFile
import org.gradle.api.tasks.InputFiles
import org.gradle.api.tasks.OutputFile
import org.gradle.api.tasks.PathSensitive
import org.gradle.api.tasks.PathSensitivity
import org.gradle.api.tasks.TaskAction
import org.gradle.work.DisableCachingByDefault

/**
 * The forbidden-API gate for one Android build variant or one JVM source set (IC-114, build plan 2.7).
 *
 * Plain English: it reads every compiled class the module makes (never library code) and refuses network,
 * process-starting, code-loading, reflection and WebView calls (ForbiddenApi.BANS) that ForbiddenApiGrants does
 * not grant to this module. It writes its report (build/reports/obhijatra/forbidden-api-<variant>.txt) before it
 * fails, so CI can read every finding. It fails with OBHIJATRA_GATE_COVERAGE first if it could not read everything
 * (an unreadable class, a jar or dex file among the classes, no classes from a module that has sources), and
 * otherwise with OBHIJATRA_FORBIDDEN_API.
 */
@DisableCachingByDefault(because = "a gate must check fresh inputs")
abstract class ForbiddenApiTask : DefaultTask() {
    /** Jars of compiled classes (Android: the variant's project-scope classes, from the Android Gradle Plugin). */
    @get:InputFiles
    @get:PathSensitive(PathSensitivity.RELATIVE)
    abstract val jars: ListProperty<RegularFile>

    /** Folders of compiled classes (Android: the variant's project-scope classes, from the Android Gradle Plugin). */
    @get:InputFiles
    @get:PathSensitive(PathSensitivity.RELATIVE)
    abstract val dirs: ListProperty<Directory>

    /** JVM modules: the source set's whole output, its classes folders and its resources folder. */
    @get:InputFiles
    @get:PathSensitive(PathSensitivity.RELATIVE)
    abstract val classesDirs: ConfigurableFileCollection

    /** The module's folder from the repository root ("android/app"); empty if unknown (then a coverage problem). */
    @get:Input
    abstract val module: Property<String>

    /** The Android variant ("debug") or JVM source set ("main") scanned. */
    @get:Input
    abstract val variantName: Property<String>

    /** This module's grants, one Grant.line() each. */
    @get:Input
    abstract val grants: ListProperty<String>

    /** Coverage and grant-list problems found while wiring; any one fails the task with OBHIJATRA_GATE_COVERAGE. */
    @get:Input
    abstract val problems: ListProperty<String>

    /** True if the module has Kotlin or Java sources, so reading no classes at all is a coverage problem. */
    @get:Input
    abstract val expectClasses: Property<Boolean>

    @get:OutputFile
    abstract val report: RegularFileProperty

    init {
        // JVM tasks set only classesDirs; Android tasks get jars and dirs from the Android Gradle Plugin.
        jars.convention(emptyList())
        dirs.convention(emptyList())
    }

    @TaskAction
    fun scan() {
        val where = module.get().ifEmpty { projectPathOf(this) }
        val variant = variantName.get()
        val reading = ClassReading(where)
        jars.get().map { it.asFile }.sortedBy { it.path }.forEach(reading::readRoot)
        dirs.get().map { it.asFile }.sortedBy { it.path }.forEach(reading::readRoot)
        classesDirs.files.sortedBy { it.path }.forEach(reading::readRoot)

        val coverage = buildList {
            addAll(problems.get())
            addAll(reading.problems)
            if (reading.classes.isEmpty() && expectClasses.get()) {
                add("$where has Kotlin or Java sources, but no compiled classes were read for $variant")
            }
        }
        val findings = reading.findings
            .distinctBy { listOf(it.className, it.rule, it.reference, it.detail) }
            .sortedBy { it.line() }
        val granted = grants.get().map { Grant.parse(it, module.get()) }
        val ungranted = ForbiddenApi.ungranted(findings, granted)
        val title = "${ForbiddenApi.CODE}: $where $variant uses APIs that only granted modules may use " +
            "(IC-114, build plan 2.7):"
        val failure = Gates.failure(name, where, coverage, listOf(title to ungranted.map { it.line() }))

        val text = buildString {
            val status = if (failure == null) "passed" else "FAILED"
            appendLine(
                "$name $status in $where (variant $variant): ${reading.classes.size} classes read from " +
                    "${reading.jarCount} jars and ${reading.folderCount} folders"
            )
            appendLine("Findings (${findings.size}):")
            for (finding in findings) {
                // The grant that allows this finding, found with ForbiddenApi's own rule, so the two never differ.
                val grant = granted.takeIf { finding !in ungranted }
                    ?.firstOrNull { ForbiddenApi.ungranted(listOf(finding), listOf(it)).isEmpty() }
                appendLine("  - ${finding.line()}" + (grant?.let { " (granted: ${it.why})" } ?: ""))
            }
            appendLine("Grants:")
            grants.get().forEach { appendLine("  $it") }
            appendLine("Classes read:")
            reading.classes.forEach { appendLine("  $it") }
            appendCoverage(coverage)
        }
        writeReport(report, text, this)
        failure?.let { throw GradleException(it) }
    }

    /** Reads class files from jars, folders and single files, collecting findings, class names and problems. */
    private class ClassReading(private val where: String) {
        val findings = mutableListOf<Finding>()
        val problems = mutableListOf<String>()
        private val names = sortedSetOf<String>()
        val classes: Set<String> get() = names
        var jarCount = 0
            private set
        var folderCount = 0
            private set

        fun readRoot(root: File) {
            val type = root.extension.lowercase()
            when {
                root.isDirectory -> readFolder(root)

                root.isFile && type == "jar" -> readJar(root)

                root.isFile && type == "class" -> readClass(root.readBytes(), root.path)

                root.exists() -> problems += "$root is neither a classes folder nor a jar, so it cannot be scanned"

                // A folder that was never made (for example, no Java sources): nothing to read.
                else -> Unit
            }
        }

        private fun readFolder(folder: File) {
            folderCount++
            val files = folder.walkTopDown()
                .onFail { file, error ->
                    problems += "$file cannot be read (${error.message}), so it cannot be scanned"
                }
                .filter { it.isFile }
                .sortedBy { it.relativeTo(folder).invariantSeparatorsPath }
            for (file in files) {
                when (file.extension.lowercase()) {
                    "class" -> readClass(file.readBytes(), file.path)

                    in PACKED ->
                        problems += "$file is a jar or dex file inside $where's compiled output; " +
                            "it cannot be scanned"
                }
            }
        }

        private fun readJar(jar: File) {
            jarCount++
            try {
                ZipFile(jar).use { zip ->
                    zip.entries().asSequence()
                        .filter { !it.isDirectory && File(it.name).extension.lowercase() == "class" }
                        .sortedBy { it.name }
                        .forEach { entry ->
                            readClass(zip.getInputStream(entry).use { it.readBytes() }, "$jar!/${entry.name}")
                        }
                }
            } catch (error: IOException) {
                problems += "$jar cannot be read as a jar (${error.message}), so it cannot be scanned"
            }
        }

        private fun readClass(bytes: ByteArray, location: String) {
            try {
                names += ForbiddenApi.className(bytes)
                findings += ForbiddenApi.scan(bytes)
            } catch (error: UnreadableClassException) {
                problems += "$location cannot be read as a class (${error.message}), so it cannot be scanned"
            }
        }

        private companion object {
            /** Files that hold code the gate cannot read, if found among compiled classes or resources. */
            val PACKED = setOf("jar", "dex")
        }
    }
}

/**
 * The manifest rules for one app build variant (IC-117; test plan SE-02), on the merged AndroidManifest.xml that
 * the Android Gradle Plugin builds for it.
 *
 * Plain English: the components other apps can start must be exactly those listed for this module and build type
 * in docs/security/exported-components.md; every activity must set `android:taskAffinity=""`; only the debug build
 * type may be debuggable and only benchmark profileable; and so on (ManifestRules). It writes its report
 * (build/reports/obhijatra/manifest-rules-<variant>.txt), with the exported rows it found in paste-ready form,
 * before it fails with OBHIJATRA_GATE_COVERAGE (it could not read everything) or OBHIJATRA_MANIFEST_RULES.
 */
@DisableCachingByDefault(because = "a gate must check fresh inputs")
abstract class ManifestRulesTask : DefaultTask() {
    @get:InputFile
    @get:PathSensitive(PathSensitivity.NONE)
    abstract val mergedManifest: RegularFileProperty

    /** The repository's exported-components list, or nothing if this build's place in the repository is unknown. */
    @get:InputFiles
    @get:PathSensitive(PathSensitivity.NONE)
    abstract val exportedList: ConfigurableFileCollection

    /** The module's folder from the repository root ("android/app"); empty if unknown (then a coverage problem). */
    @get:Input
    abstract val module: Property<String>

    @get:Input
    abstract val buildType: Property<String>

    @get:Input
    abstract val namespace: Property<String>

    @get:Input
    abstract val applicationId: Property<String>

    /** The build type's own debuggable setting, as the Android Gradle Plugin reports it. */
    @get:Input
    abstract val debuggable: Property<Boolean>

    /** Extra aapt2 options for this variant (aapt2's --debug-mode makes an app debuggable). */
    @get:Input
    abstract val aaptParameters: ListProperty<String>

    /** Coverage and grant-list problems found while wiring; any one fails the task with OBHIJATRA_GATE_COVERAGE. */
    @get:Input
    abstract val problems: ListProperty<String>

    @get:OutputFile
    abstract val report: RegularFileProperty

    @TaskAction
    fun verify() {
        val where = module.get().ifEmpty { projectPathOf(this) }
        val type = buildType.get()
        val coverage = problems.get().toMutableList()
        val listFile = exportedListFile(coverage)

        val found = mutableListOf<String>()
        var rows = emptyList<String>()
        if (listFile != null) {
            val list = try {
                ExportedList.parse(listFile.readText())
            } catch (error: IllegalArgumentException) {
                found += "$where $type: ${Repository.EXPORTED_COMPONENTS} ${error.message}"
                null
            }
            if (list != null) {
                val variant = ManifestRules.Variant(
                    module = module.get(),
                    buildType = type,
                    namespace = namespace.get(),
                    applicationId = applicationId.get(),
                    debuggable = debuggable.get(),
                    aaptParameters = aaptParameters.get()
                )
                val result = ManifestRules.check(mergedManifest.get().asFile.readText(), list, variant)
                found += result.problems
                rows = result.rowsFound
            }
        }
        val title = "${ManifestRules.CODE}: $where $type breaks the manifest rules (IC-117, SE-02):"
        val failure = Gates.failure(name, where, coverage, listOf(title to found))

        val text = buildString {
            appendLine("$name ${if (failure == null) "passed" else "FAILED"} in $where (build type $type)")
            appendLine("Problems (${found.size}):")
            found.forEach { appendLine("  - $it") }
            appendLine("Exported rows found in the merged manifest:")
            rows.forEach { appendLine("  $it") }
            appendCoverage(coverage)
        }
        writeReport(report, text, this)
        failure?.let { throw GradleException(it) }
    }

    /** The one exported-components list, or null after adding the reason it cannot be read to [coverage]. */
    private fun exportedListFile(coverage: MutableList<String>): File? {
        val files = exportedList.files.toList()
        coverage += when {
            files.isEmpty() ->
                "${Repository.EXPORTED_COMPONENTS} cannot be found, because the gates cannot " +
                    "place this build in the repository"

            files.size > 1 -> "more than one exported-components list was given: $files"

            !files.single().isFile -> "${files.single()} does not exist"

            else -> return files.single()
        }
        return null
    }
}

/**
 * The per-project aggregate of a code gate: `forbiddenApiGate` in every project, and `manifestRules` in apps.
 *
 * Plain English: it depends on every scan (or manifest check) of the project, and fails with
 * OBHIJATRA_GATE_COVERAGE if a build variant or source set it must see (the floor: debug and release in Android
 * modules, main in JVM modules) was not wired, or if the project has any coverage problem. A gate that was never
 * wired for a variant can therefore not pass in silence.
 */
@DisableCachingByDefault(because = "a gate must check fresh inputs")
abstract class CodeGateCoverageTask : DefaultTask() {
    @get:Input
    abstract val gateName: Property<String>

    @get:Input
    abstract val projectPath: Property<String>

    /** The variants or source sets that must be checked (the floor). */
    @get:Input
    abstract val required: ListProperty<String>

    /** The variants or source sets that were wired with their own task. */
    @get:Input
    abstract val wired: ListProperty<String>

    /** Coverage and grant-list problems found while wiring. */
    @get:Input
    abstract val problems: ListProperty<String>

    @get:OutputFile
    abstract val report: RegularFileProperty

    @TaskAction
    fun verify() {
        val checked = wired.get()
        val gaps = problems.get() + (required.get() - checked.toSet()).map { "$it was not checked" }
        val failure = Gates.failure(gateName.get(), projectPath.get(), gaps, emptyList())
        val text = buildString {
            appendLine("${gateName.get()} ${if (failure == null) "passed" else "FAILED"} in ${projectPath.get()}")
            appendLine("Checked: ${checked.joinToString().ifEmpty { "nothing" }}")
            appendLine("Required: ${required.get().joinToString().ifEmpty { "nothing" }}")
            appendCoverage(gaps)
        }
        writeReport(report, text, this)
        failure?.let { throw GradleException(it) }
    }
}

/** The project path of a task (":app" for ":app:forbiddenApiDebug"), read from the task's own path. */
private fun projectPathOf(task: DefaultTask): String = task.path.removeSuffix(":${task.name}").ifEmpty { ":" }

/** Ends a report with its coverage problems, if any (they are not findings, so they do not start with "  - "). */
private fun StringBuilder.appendCoverage(coverage: List<String>) {
    if (coverage.isEmpty()) return
    appendLine("Coverage problems (${coverage.size}), ${Coverage.CODE}:")
    coverage.forEach { appendLine("  * $it") }
}

private fun writeReport(report: RegularFileProperty, text: String, task: DefaultTask) {
    val file = report.get().asFile
    file.parentFile.mkdirs()
    file.writeText(text)
    task.logger.lifecycle(text.lineSequence().first())
}
