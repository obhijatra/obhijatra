// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import java.io.File
import java.nio.file.Files
import java.util.zip.ZipEntry
import java.util.zip.ZipOutputStream
import org.gradle.api.GradleException
import org.gradle.api.Project
import org.gradle.api.tasks.SourceSetContainer
import org.gradle.testfixtures.ProjectBuilder
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

/**
 * How the code gates are connected with a build, and their tasks, in projects that Gradle makes in memory. The Android
 * Gradle Plugin is not here, so what is connected with Android modules is shown by tools/ci/gate_traps.sh; here, its
 * absence shows the named error of a build whose gates cannot load it.
 */
class CodeGatesTest {
    @get:Rule
    val temporary = TemporaryFolder()

    private lateinit var root: Project
    private lateinit var engineParent: Project
    private lateinit var engine: Project
    private lateinit var consumer: Project

    @Before
    fun fixtures() {
        val rootDir = temporary.newFolder("build")
        root = ProjectBuilder.builder().withName("root").withProjectDir(rootDir).build()
        engineParent = child(root, "engine", File(rootDir, "engine"))
        engine = child(engineParent, "javarosa", File(rootDir, "engine/javarosa"))
        consumer = child(root, "consumer", File(rootDir, "consumer"))
        for (project in listOf(engine, consumer)) {
            project.pluginManager.apply("java-library")
        }
    }

    // ---- Wiring

    @Test
    fun jvmProjectGetsItsScanAndHooks() {
        root.pluginManager.apply(GatesPlugin::class.java)
        val scan = consumer.tasks.getByName("forbiddenApiMain") as ForbiddenApiTask
        assertEquals("main", scan.variantName.get())
        assertEquals(null, consumer.tasks.findByName("forbiddenApiTest"))
        val main = consumer.extensions.getByType(SourceSetContainer::class.java).getByName("main")
        assertTrue("the scan reads classes and resources", scan.classesDirs.files.containsAll(main.output.files))
        assertTrue(scan.report.get().asFile.path.endsWith("reports/obhijatra/forbidden-api-main.txt"))
        assertEquals("a module without a grant may share code", emptySet<File>(), scan.sources.files)

        assertDependsOn(consumer, CodeGates.FORBIDDEN_API_GATE, "forbiddenApiMain")
        for (hook in listOf("assemble", "check", GatesPlugin.ALL_GATES)) {
            assertDependsOn(consumer, hook, CodeGates.FORBIDDEN_API_GATE)
        }

        // Classes are expected once src/main holds Kotlin or Java (read when the task runs).
        assertEquals(false, scan.expectClasses.get())
        File(consumer.projectDir, "src/main/kotlin/fixture/Code.kt").apply { parentFile.mkdirs() }
            .writeText("package fixture\n")
        assertEquals(true, scan.expectClasses.get())
    }

    @Test
    fun everySourceSetIsScannedWhateverTheOrderButNotCodeForTests() {
        val sourceSets = consumer.extensions.getByType(SourceSetContainer::class.java)
        sourceSets.create("integration")
        consumer.pluginManager.apply("java-test-fixtures")
        root.pluginManager.apply(GatesPlugin::class.java)
        sourceSets.create("extra") // made after the gates were applied
        val gate = consumer.tasks.getByName(CodeGates.FORBIDDEN_API_GATE) as CodeGateCoverageTask
        assertEquals(listOf("extra", "integration", "main"), gate.wired.get())
        assertEquals(CodeGates.JVM_FLOOR, gate.required.get())
        assertDependsOn(consumer, CodeGates.FORBIDDEN_API_GATE, "forbiddenApiIntegration")
        assertDependsOn(consumer, CodeGates.FORBIDDEN_API_GATE, "forbiddenApiExtra")
        assertEquals(null, consumer.tasks.findByName("forbiddenApiTest"))
        assertEquals(null, consumer.tasks.findByName("forbiddenApiTestFixtures"))
    }

    @Test
    fun everyProjectHasTheCoverageTask() {
        root.pluginManager.apply(GatesPlugin::class.java)
        val floors = listOf(
            root to emptyList<String>(),
            engineParent to emptyList<String>(),
            engine to CodeGates.JVM_FLOOR,
            consumer to CodeGates.JVM_FLOOR
        )
        for ((project, floor) in floors) {
            val gate = project.tasks.getByName(CodeGates.FORBIDDEN_API_GATE) as CodeGateCoverageTask
            assertEquals(project.path, floor, gate.required.get())
            assertDependsOn(project, GatesPlugin.ALL_GATES, CodeGates.FORBIDDEN_API_GATE)
            assertEquals(project.path, null, project.tasks.findByName(CodeGates.MANIFEST_RULES))
        }
    }

    @Test
    fun anAppWaitsForTheScansOfWhatGoesIntoIt() {
        root.pluginManager.apply(GatesPlugin::class.java)
        // As an Android library has them.
        for (variant in listOf("Debug", "Release")) consumer.tasks.register("forbiddenApi$variant")
        val app = child(root, "app", File(root.projectDir, "app"))

        fun scans(vararg types: String) = CodeGates.scansOfOthers(app, types.toList()).sorted()

        val plain = listOf(":engine:forbiddenApiGate", ":engine:javarosa:forbiddenApiGate", ":forbiddenApiGate")
        assertEquals((plain + ":consumer:forbiddenApiDebug").sorted(), scans("debug"))
        // A build type that the module has not got: the one that is taken instead.
        assertEquals((plain + ":consumer:forbiddenApiRelease").sorted(), scans("shrunk", "release"))
        // Nobody knows which: all of them.
        assertEquals((plain + ":consumer:forbiddenApiGate").sorted(), scans("other"))
    }

    @Test
    fun trapBuildOutsideTheRepositoryIsACoverageGap() {
        // Gradle's test projects include no build, so the gates cannot find android/build-logic.
        root.pluginManager.apply(GatesPlugin::class.java)
        expectFailure(Coverage.CODE, "nobody knows where :consumer is in the repository") { runGate(consumer) }
        val scan = consumer.tasks.getByName("forbiddenApiMain") as ForbiddenApiTask
        assertEquals("", scan.module.get())
        assertEquals(emptyList<String>(), scan.grants.get())
        assertHas(scan.problems.get(), "the gates must come from android/build-logic")
    }

    @Test
    fun repositoryIsFoundFromBuildLogic() {
        val repo = temporary.newFolder("repo")
        File(repo, ".github/CODEOWNERS").apply { parentFile.mkdirs() }.writeText("# made-up marker\n")
        val buildLogic = File(repo, "android/build-logic").apply { mkdirs() }
        val found = Repository.root(listOf(buildLogic))
        assertEquals(repo.canonicalFile, found)
        assertEquals("android/app", Repository.folder(found, File(repo, "android/app")))
        assertEquals("other/app", Repository.folder(found, File(repo, "other/app")))
        assertEquals("android", Repository.folder(found, File(repo, "android")))
        assertEquals(null, Repository.folder(found, repo))
        assertEquals(null, Repository.folder(found, temporary.newFolder("elsewhere")))
        assertEquals(null, Repository.folder(null, File(repo, "android/app")))

        // Two candidates, a build-logic outside android/, or no marker: the root is unknown.
        val other = File(temporary.newFolder("other"), "android/build-logic").apply { mkdirs() }
        assertEquals(null, Repository.root(listOf(buildLogic, other)))
        assertEquals(null, Repository.root(listOf(other)))
        assertEquals(null, Repository.root(listOf(File(repo, "build-logic").apply { mkdirs() })))
        assertEquals(null, Repository.root(emptyList()))
    }

    @Test
    fun trapBuildSrcIsACoverageGap() {
        File(root.rootDir, "buildSrc").mkdirs()
        assertHas(Coverage.problems(root), "the build has a buildSrc folder, which Gradle builds without the gates")
        assertEquals(emptyList<String>(), Coverage.problems(consumer).filter { "buildSrc" in it })
    }

    @Test
    fun trapAndroidApiThatCannotBeLoadedIsANamedCoverageGap() {
        // The tests run without the Android Gradle Plugin's classes, like a build that loads it apart from the gates.
        val inputs = CodeGateInputs(consumer)
        expectFailure(Coverage.CODE, ":consumer is an Android module, but the gates cannot load") {
            CodeGates.guarded(consumer) { AndroidWiring.library(inputs) }
        }
    }

    @Test
    fun trapUnwiredFloorIsACoverageGap() {
        val project = lone("floor")
        val gap = coverageTask(project, "unwired", wired = listOf("debug"))
        expectFailure(Coverage.CODE, "forbiddenApiGate cannot see everything in :app", "release was not checked") {
            gap.verify()
        }
        assertEquals("forbiddenApiGate FAILED in :app", gap.report.get().asFile.readLines().first())

        val full = coverageTask(project, "wired", wired = listOf("debug", "gatetrap", "release"))
        full.verify()
        assertEquals("forbiddenApiGate passed in :app", full.report.get().asFile.readLines().first())
    }

    // ---- The forbidden-API scan task

    @Test
    fun trapScanTaskRefusesACompiledSocket() {
        val classes = temporary.newFolder("classes")
        copyTrap("SocketTrap", classes)
        val scan = scanTask(lone("scan"), "debug") { classesDirs.from(classes) }
        expectFailure(
            ForbiddenApi.CODE,
            "android/app (debug) uses what only a few reviewed places may use.",
            "android/docs/decisions/06-what-the-build-refuses.md",
            "  - [NET] $TRAPS.SocketTrap (",
            "uses java.net.Socket"
        ) { scan.scan() }
        // The report is written before the failure.
        val report = scan.report.get().asFile.readLines()
        assertEquals(
            "forbiddenApiDebug FAILED in android/app: 1 classes of variant debug",
            report.first()
        )
        assertTrue(report.toString(), report.any { it.startsWith("  - [NET] $TRAPS.SocketTrap (") })
        assertEquals("  $TRAPS.SocketTrap", report.last())
        assertEquals("Classes read:", report[report.size - 2])
    }

    @Test
    fun scanTaskReadsEveryClassInAJar() {
        val jar = File(temporary.newFolder("jars"), "classes.jar")
        ZipOutputStream(jar.outputStream()).use { zip ->
            zip.putNextEntry(ZipEntry("$TRAP_FOLDER/SocketTrap.class"))
            zip.write(trapBytes("SocketTrap"))
            zip.closeEntry()
        }
        val project = lone("jar")
        val scan = scanTask(project, "release") { jars.add(project.layout.file(project.provider { jar })) }
        expectFailure(ForbiddenApi.CODE, "android/app (release)", "uses java.net.Socket") { scan.scan() }
        assertEquals(
            "forbiddenApiRelease FAILED in android/app: 1 classes of variant release",
            scan.report.get().asFile.readLines().first()
        )
    }

    @Test
    fun whatAGrantAllowsPassesAndIsInTheReport() {
        val scan = scanTask(lone("granted"), "debug") {
            classesDirs.from(folderWith("SocketTrap"))
            grants.set(listOf(SOCKET_GRANT.line()))
        }
        scan.scan()
        val report = scan.report.get().asFile.readText()
        assertTrue(report, report.startsWith("forbiddenApiDebug passed in android/app: "))
        assertTrue(report, report.contains("uses java.net.Socket (allowed: Made up for this test.)\n"))
    }

    @Test
    fun trapGrantThatNothingUses() {
        val project = lone("unused")

        fun scan(variant: String, grant: Grant, readsMain: Boolean = true) = scanTask(project, variant) {
            classesDirs.from(folderWith("CleanControl"))
            grants.set(listOf(grant.line()))
            this.readsMain.set(readsMain)
        }.scan()

        expectFailure(ForbiddenApi.CODE, "these grants are used no more", "java.net.Socket in ${SOCKET_GRANT.where}") {
            scan("debug", SOCKET_GRANT)
        }
        // Not all code is in all builds: these two say nothing about the grant.
        scan("release", SOCKET_GRANT.copy(where = SOCKET_GRANT.where.replace("/src/main/", "/src/debug/")))
        scan("extra", SOCKET_GRANT, readsMain = false)
    }

    @Test
    fun trapCodeFromOutsideTheFolderOfAModule() {
        val modules = temporary.newFolder("modules").canonicalFile
        val main = source(modules, "network/src/main/kotlin/Traps.kt").parentFile
        val generated = source(modules, "network/build/generated/x/Made.kt").parentFile
        grantedScan("inside", File(modules, "network"), main, generated).scan()

        for (outside in listOf("network-more/src/A.kt", "other/src/B.kt")) {
            val file = source(modules, outside)
            // However the way to it is written.
            for (folder in listOf(file.parentFile, File(main, "../../../../$outside/.."))) {
                expectFailure(Coverage.CODE, "compiles code from outside its folder: $file") {
                    grantedScan("outside", File(modules, "network"), main, folder).scan()
                }
            }
        }
    }

    @Test
    fun trapALinkThatLeadsOutOfTheFolderOfAModule() {
        val top = temporary.newFolder("linked").canonicalFile
        val elsewhere = source(top, "elsewhere/x/Far.kt")
        val module = File(top, "network")
        // The folder of the source files itself, one in it, and a single file.
        for ((link, target) in mapOf("a" to "elsewhere", "b/x" to "elsewhere/x", "c/Near.kt" to "elsewhere/x/Far.kt")) {
            val place = File(module, link).apply { parentFile.mkdirs() }
            Files.createSymbolicLink(place.toPath(), File(top, target).toPath())
            expectFailure(Coverage.CODE, "compiles code from outside its folder: $elsewhere") {
                grantedScan("linked", module, File(module, link.substringBefore('/'))).scan()
            }
        }
    }

    @Test
    fun trapASecondFileWithTheNameOfOneThatHasAGrant() {
        val module = temporary.newFolder("named").canonicalFile
        val main = File(module, "src/main/java")
        val granted = source(main, "$TRAP_FOLDER/Traps.kt")
        source(main, "other/Fields.kt")
        source(module, "src/debug/java/other/Fields.kt")
        val debug = File(module, "src/debug/java")
        grantedScan("once", module, main, debug).scan()
        // Its package may say anything, wherever it is.
        for (other in listOf("src/main/java/elsewhere/Traps.kt", "src/debug/java/$TRAP_FOLDER/Traps.kt")) {
            val second = source(module, other)
            expectFailure(Coverage.CODE, "so give them different names: ", granted.path, second.path) {
                grantedScan("twice", module, main, debug).scan()
            }
            second.delete()
        }
    }

    @Test
    fun trapNoClassesFromAModuleWithSourcesIsACoverageGap() {
        val empty = temporary.newFolder("empty")
        val project = lone("empty")
        val scan = scanTask(project, "debug") { classesDirs.from(empty) }
        expectFailure(
            Coverage.CODE,
            "forbiddenApiDebug cannot see everything in android/app",
            "android/app has Kotlin or Java, but no compiled class was there for debug"
        ) { scan.scan() }
        assertTrue(scan.report.get().asFile.readLines().first().startsWith("forbiddenApiDebug FAILED in android/app"))

        // A module with no sources may compile nothing.
        scanTask(project, "release") {
            classesDirs.from(empty)
            expectClasses.set(false)
        }.scan()
    }

    @Test
    fun trapJarOrDexInsideCompiledOutputIsACoverageGap() {
        val output = temporary.newFolder("output")
        File(output, "lib/hidden.dex").apply { parentFile.mkdirs() }.writeBytes(byteArrayOf(0x64, 0x65, 0x78))
        val scan = scanTask(lone("packed"), "main") {
            classesDirs.from(output)
            expectClasses.set(false)
        }
        expectFailure(Coverage.CODE, "hidden.dex holds code that cannot be read here") {
            scan.scan()
        }
    }

    @Test
    fun trapUnreadableClassIsACoverageGap() {
        val output = temporary.newFolder("broken")
        File(output, "Broken.class").writeText("not a class file")
        val scan = scanTask(lone("broken"), "debug") { classesDirs.from(output) }
        expectFailure(Coverage.CODE, "Broken.class cannot be read (not a class file:") { scan.scan() }
    }

    // ---- The task of the manifest rules

    @Test
    fun aManifestThatIsLikeTheListsPasses() {
        val rules = manifestTask(lone("listed"))
        rules.verify()
        val report = rules.report.get().asFile.readLines()
        assertEquals("manifestRulesDebug passed in android/app: build type debug", report.first())
        assertEquals("Problems (0):", report[1])
        assertTrue(report.toString(), report.any { it.startsWith("  | ") && "MainActivity" in it })
    }

    @Test
    fun trapManifestWithOnePartMore() {
        val extra = "<activity android:name=\".Extra\" android:exported=\"true\" android:taskAffinity=\"\" />"
        val rules =
            manifestTask(lone("manifest"), manifest = MANIFEST.replace("</application>", "$extra</application>"))
        val row = "| android/app | debug | activity | io.github.obhijatra.app.Extra | - | - | - | - | ? |"
        expectFailure(ManifestRules.CODE, "breaks these rules:", "- not in ${ReviewedList.EXPORTED.path}: $row") {
            rules.verify()
        }
        // The report is written before the failure, with the row to copy.
        val report = rules.report.get().asFile.readLines()
        assertEquals("manifestRulesDebug FAILED in android/app: build type debug", report.first())
        assertTrue(report.toString(), "  $row" in report)
    }

    @Test
    fun trapListThatIsNotThere() {
        val rules = manifestTask(lone("no-list"), requests = null)
        expectFailure(Coverage.CODE, "${ReviewedList.REQUESTS.path} is not there") { rules.verify() }
    }

    @Test
    fun trapListThatCannotBeRead() {
        val rules = manifestTask(lone("broken-list"), exported = EXPORTED.replace("| Kind |", "| Sort |"))
        expectFailure(ManifestRules.CODE, "${ReviewedList.EXPORTED.path}, line 1: ") { rules.verify() }
    }

    @Test
    fun trapRowForAnAppOrABuildTypeThatIsNotThere() {
        val lost = EXPORTED + EXPORTED.trim().lines().last().replace("android/app", "android/shop") + "\n"
        expectFailure(ManifestRules.CODE, "line 6: there is no app android/shop") {
            manifestTask(lone("lost-app"), exported = lost).verify()
        }
        expectFailure(ManifestRules.CODE, "line 5: there is no build type [relaese]") {
            manifestTask(lone("lost-type"), exported = EXPORTED.replace("| all |", "| debug, relaese |")).verify()
        }
    }

    // ---- Helpers

    private fun child(parent: Project, name: String, dir: File): Project {
        dir.mkdirs()
        return ProjectBuilder.builder().withName(name).withParent(parent).withProjectDir(dir).build()
    }

    /** A project of its own, in a folder no test uses for anything else. */
    private fun lone(name: String): Project =
        ProjectBuilder.builder().withProjectDir(temporary.newFolder("project-$name")).build()

    private fun runGate(project: Project) {
        (project.tasks.getByName(CodeGates.FORBIDDEN_API_GATE) as CodeGateCoverageTask).verify()
    }

    private fun coverageTask(project: Project, name: String, wired: List<String>): CodeGateCoverageTask =
        project.tasks.register(name, CodeGateCoverageTask::class.java) {
            gateName.set(CodeGates.FORBIDDEN_API_GATE)
            projectPath.set(":app")
            required.set(CodeGates.ANDROID_FLOOR)
            this.wired.set(wired)
            problems.set(emptyList<String>())
            report.set(project.layout.buildDirectory.file("reports/obhijatra/$name.txt"))
        }.get()

    private fun scanTask(project: Project, variant: String, configure: ForbiddenApiTask.() -> Unit): ForbiddenApiTask =
        project.tasks.register("forbiddenApi${CodeGates.cap(variant)}", ForbiddenApiTask::class.java) {
            module.set(APP)
            variantName.set(variant)
            grants.set(emptyList<String>())
            problems.set(emptyList<String>())
            readsMain.set(true)
            expectClasses.set(true)
            folder.set(project.projectDir)
            report.set(project.layout.buildDirectory.file("reports/obhijatra/forbidden-api-$variant.txt"))
            configure()
        }.get()

    /** A scan in which all is right but perhaps where the source files in [folders] are. */
    private fun grantedScan(name: String, module: File, vararg folders: File): ForbiddenApiTask {
        val project = ProjectBuilder.builder().withProjectDir(temporary.newFolder()).build()
        return scanTask(project, name) {
            classesDirs.from(folderWith("SocketTrap"))
            grants.set(listOf(SOCKET_GRANT.line()))
            sources.from(*folders)
            folder.set(module)
        }
    }

    private fun source(folder: File, path: String): File =
        File(folder, path).apply { parentFile.mkdirs() }.apply { writeText("package made.up\n") }

    /** Each list is the text of its page, or null if there is none. */
    private fun manifestTask(
        project: Project,
        exported: String? = EXPORTED,
        requests: String? = REQUESTS,
        manifest: String = MANIFEST
    ): ManifestRulesTask {
        val top = temporary.newFolder()
        val pages = mapOf(ReviewedList.EXPORTED to exported, ReviewedList.REQUESTS to requests).map { (list, text) ->
            File(top, list.path).also { file ->
                file.parentFile.mkdirs()
                text?.let(file::writeText)
            }
        }
        return project.tasks.register("manifestRulesDebug", ManifestRulesTask::class.java) {
            mergedManifest.set(File(top, "AndroidManifest.xml").apply { writeText(manifest) })
            lists.from(pages)
            module.set(APP)
            buildType.set("debug")
            buildTypes.set(listOf("debug", "release"))
            namespace.set("io.github.obhijatra.app")
            applicationId.set("io.github.obhijatra.app.debug")
            debuggable.set(true)
            aaptParameters.set(emptyList<String>())
            problems.set(emptyList<String>())
            report.set(project.layout.buildDirectory.file("reports/obhijatra/manifest-rules-debug.txt"))
        }.get()
    }

    /** A trap class compiled by build-logic's own Kotlin (forbiddentraps/Traps.kt), read from the test classpath. */
    private fun trapBytes(name: String): ByteArray =
        checkNotNull(javaClass.classLoader.getResourceAsStream("$TRAP_FOLDER/$name.class")) { "no trap class $name" }
            .use { it.readBytes() }

    private fun copyTrap(name: String, folder: File) {
        File(folder, "$TRAP_FOLDER/$name.class").apply { parentFile.mkdirs() }.writeBytes(trapBytes(name))
    }

    private fun folderWith(trap: String): File = temporary.newFolder().also { copyTrap(trap, it) }

    private fun assertDependsOn(project: Project, task: String, dependency: String) {
        val names = project.tasks.getByName(task).taskDependencies.getDependencies(null).map { it.name }
        assertTrue("${project.path}:$task should depend on $dependency, but depends on $names", dependency in names)
    }

    private fun assertHas(problems: List<String>, expected: String) {
        assertTrue("expected a problem containing \"$expected\" in $problems", problems.any { it.contains(expected) })
    }

    private fun expectFailure(vararg expected: String, block: () -> Unit) {
        try {
            block()
            fail("expected a failure containing ${expected.toList()}")
        } catch (error: GradleException) {
            val text = generateSequence<Throwable>(error) { it.cause }.mapNotNull { it.message }.joinToString(" | ")
            expected.forEach { assertTrue("expected \"$it\" in: $text", text.contains(it)) }
        }
    }

    private companion object {
        const val APP = "android/app"
        const val TRAPS = "io.github.obhijatra.buildlogic.forbiddentraps"
        const val TRAP_FOLDER = "io/github/obhijatra/buildlogic/forbiddentraps"

        val SOCKET_GRANT =
            Grant("$APP/src/main/java/$TRAP_FOLDER/Traps.kt", "java.net.Socket", "Made up for this test.")

        val MANIFEST = """
            <manifest xmlns:android="${ManifestRules.ANDROID_NS}">
            <uses-permission android:name="android.permission.CAMERA" />
            <application ${settings()}>
            <activity android:name=".MainActivity" android:exported="true" android:taskAffinity="" />
            </application>
            </manifest>
        """.trimIndent()

        /** The attributes that every build has to have. */
        fun settings(): String = ManifestRules.settings.filterValues { it != null }
            .map { (name, value) -> "android:$name=\"$value\"" }.joinToString(" ")

        val EXPORTED = """
            # Made up

            | Module | Build types | Kind | Component | Permission needed | Actions | Categories | Data | Why, and what guards it |
            |---|---|---|---|---|---|---|---|---|
            | android/app | all | activity | io.github.obhijatra.app.MainActivity | - | - | - | - | Made up. |

        """.trimIndent()

        val REQUESTS = """
            | Module | Build types | Element | Name | Limits | Brought by | Why |
            |---|---|---|---|---|---|---|
            | android/app | all | uses-permission | android.permission.CAMERA | - | us | Made up. |
        """.trimIndent()
    }
}
