// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import java.io.File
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
 * Seeded traps for the code gates' wiring and tasks (Wave 1 step 2c): the forbidden-API scan, the manifest rules
 * and their per-project aggregates, run in Gradle's in-memory test projects. The Android Gradle Plugin is not on
 * the test classpath, so its wiring is proven in CI (tools/ci/gate_traps.sh); here, its absence proves the named
 * error a build gets when the gates cannot load it.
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

        assertDependsOn(consumer, "jar", "forbiddenApiMain")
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
    fun everySourceSetExceptTestIsScannedWhateverTheOrder() {
        val sourceSets = consumer.extensions.getByType(SourceSetContainer::class.java)
        sourceSets.create("integration")
        root.pluginManager.apply(GatesPlugin::class.java)
        sourceSets.create("extra") // made after the gates were applied
        val gate = consumer.tasks.getByName(CodeGates.FORBIDDEN_API_GATE) as CodeGateCoverageTask
        assertEquals(listOf("extra", "integration", "main"), gate.wired.get())
        assertEquals(CodeGates.JVM_FLOOR, gate.required.get())
        assertDependsOn(consumer, CodeGates.FORBIDDEN_API_GATE, "forbiddenApiIntegration")
        assertDependsOn(consumer, CodeGates.FORBIDDEN_API_GATE, "forbiddenApiExtra")
        assertEquals(null, consumer.tasks.findByName("forbiddenApiTest"))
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
    fun appBuildsWaitForEveryOtherProjectsScan() {
        val expected = listOf(":forbiddenApiGate", ":engine:forbiddenApiGate", ":engine:javarosa:forbiddenApiGate")
        assertEquals(expected.sorted(), otherForbiddenApiGates(consumer).sorted())
    }

    @Test
    fun trapBuildOutsideTheRepositoryIsACoverageGap() {
        // Gradle's test projects include no build, so the gates cannot find android/build-logic.
        root.pluginManager.apply(GatesPlugin::class.java)
        expectFailure(Coverage.CODE, "cannot place this build in the repository") { runGate(consumer) }
        val scan = consumer.tasks.getByName("forbiddenApiMain") as ForbiddenApiTask
        assertEquals("", scan.module.get())
        assertEquals(emptyList<String>(), scan.grants.get())
        assertHas(scan.problems.get(), "the gates must come from the included build <repo>/android/build-logic")
    }

    @Test
    fun repositoryIsFoundFromBuildLogic() {
        val repo = temporary.newFolder("repo")
        File(repo, ".github/CODEOWNERS").apply { parentFile.mkdirs() }.writeText("# made-up marker\n")
        val buildLogic = File(repo, "android/build-logic").apply { mkdirs() }
        val found = Repository.root(listOf(buildLogic))
        assertEquals(repo.canonicalFile, found)
        assertEquals("android/app", Repository.moduleId(found, File(repo, "android/app")))
        assertEquals("spikes/s-18-1/app", Repository.moduleId(found, File(repo, "spikes/s-18-1/app")))
        assertEquals("android", Repository.moduleId(found, File(repo, "android")))
        assertEquals(null, Repository.moduleId(found, repo))
        assertEquals(null, Repository.moduleId(found, temporary.newFolder("elsewhere")))
        assertEquals(null, Repository.moduleId(null, File(repo, "android/app")))

        // Two candidates, a build-logic outside android/, or no marker: the root is unknown.
        val other = File(temporary.newFolder("other"), "android/build-logic").apply { mkdirs() }
        assertEquals(null, Repository.root(listOf(buildLogic, other)))
        assertEquals(null, Repository.root(listOf(other)))
        assertEquals(null, Repository.root(listOf(File(repo, "build-logic").apply { mkdirs() })))
        assertEquals(null, Repository.root(emptyList()))
    }

    @Test
    fun trapTestFixturesAreACoverageGap() {
        consumer.pluginManager.apply(CodeGates.TEST_FIXTURES_PLUGIN)
        root.pluginManager.apply(GatesPlugin::class.java)
        expectFailure(Coverage.CODE, ":consumer applies java-test-fixtures: test fixtures are not scanned yet") {
            runGate(consumer)
        }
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
        expectFailure(Coverage.CODE, ":consumer applies an Android plugin, but the gates cannot load") {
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
            "android/app debug uses APIs that only granted modules may use (IC-114, build plan 2.7):",
            "  - [NET] $TRAPS.SocketTrap (",
            "uses java.net.Socket"
        ) { scan.scan() }
        // The report is written before the failure.
        val report = scan.report.get().asFile.readLines()
        assertEquals(
            "forbiddenApiDebug FAILED in android/app (variant debug): 1 classes read from 0 jars and 1 folders",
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
        expectFailure(ForbiddenApi.CODE, "android/app release uses APIs", "uses java.net.Socket") { scan.scan() }
        assertEquals(
            "forbiddenApiRelease FAILED in android/app (variant release): 1 classes read from 1 jars and 0 folders",
            scan.report.get().asFile.readLines().first()
        )
    }

    @Test
    fun grantedFindingPassesAndIsMarkedInTheReport() {
        val classes = temporary.newFolder("granted")
        copyTrap("SocketTrap", classes)
        val grant = Grant(module = APP, rule = ApiRule.NET, why = "A made-up grant for this test.")
        val scan = scanTask(lone("granted"), "debug") {
            classesDirs.from(classes)
            grants.set(listOf(grant.line()))
        }
        scan.scan()
        val report = scan.report.get().asFile.readText()
        assertTrue(report, report.startsWith("forbiddenApiDebug passed in android/app (variant debug): "))
        assertTrue(report, report.contains("uses java.net.Socket (granted: A made-up grant for this test.)\n"))
        assertTrue(report, report.contains("Grants:\n  ${grant.line()}\n"))
    }

    @Test
    fun trapNoClassesFromAModuleWithSourcesIsACoverageGap() {
        val empty = temporary.newFolder("empty")
        val project = lone("empty")
        val scan = scanTask(project, "debug") { classesDirs.from(empty) }
        expectFailure(
            Coverage.CODE,
            "forbiddenApiDebug cannot see everything in android/app",
            "android/app has Kotlin or Java sources, but no compiled classes were read for debug"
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
        expectFailure(Coverage.CODE, "hidden.dex is a jar or dex file inside android/app's compiled output") {
            scan.scan()
        }
    }

    @Test
    fun trapUnreadableClassIsACoverageGap() {
        val output = temporary.newFolder("broken")
        File(output, "Broken.class").writeText("not a class file")
        val scan = scanTask(lone("broken"), "debug") { classesDirs.from(output) }
        expectFailure(Coverage.CODE, "Broken.class cannot be read as a class") { scan.scan() }
    }

    // ---- The manifest-rules task

    @Test
    fun manifestRulesTaskFailsByNameAndWritesItsReport() {
        val extra = "        <activity android:name=\"io.github.obhijatra.app.GateTrapExtra\" " +
            "android:exported=\"true\" android:taskAffinity=\"\" />\n"
        val manifest = MANIFEST.replace("    </application>", "$extra    </application>")
        val rules = manifestTask(lone("manifest"), LIST, manifest)
        expectFailure(
            ManifestRules.CODE,
            "android/app debug breaks the manifest rules (IC-117, SE-02):",
            "  - android/app debug: activity io.github.obhijatra.app.GateTrapExtra is exported but not listed"
        ) { rules.verify() }
        val report = rules.report.get().asFile.readLines()
        assertEquals("manifestRulesDebug FAILED in android/app (build type debug)", report.first())
        assertEquals(report.toString(), 1, report.count { it.startsWith("  - ") })
        assertTrue(report.toString(), "Exported rows found in the merged manifest:" in report)
        assertTrue(report.toString(), report.any { it.startsWith("  | ") && "GateTrapExtra" in it })
    }

    @Test
    fun manifestRulesTaskPassesAListedManifest() {
        val rules = manifestTask(lone("listed"), LIST, MANIFEST)
        rules.verify()
        val report = rules.report.get().asFile.readLines()
        assertEquals("manifestRulesDebug passed in android/app (build type debug)", report.first())
        assertEquals("Problems (0):", report[1])
        assertTrue(report.toString(), report.any { it.startsWith("  | ") && "MainActivity" in it })
    }

    @Test
    fun trapMissingExportedListIsACoverageGap() {
        val rules = manifestTask(lone("unplaced"), null, MANIFEST)
        expectFailure(Coverage.CODE, "${Repository.EXPORTED_COMPONENTS} cannot be found") { rules.verify() }
    }

    @Test
    fun trapBrokenExportedListFailsTheManifestRulesWithItsLine() {
        val rules = manifestTask(lone("broken-list"), LIST.replace("| Why |", "| Reason |"), MANIFEST)
        expectFailure(ManifestRules.CODE, "android/app debug: ${Repository.EXPORTED_COMPONENTS} line 4: ") {
            rules.verify()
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
            expectClasses.set(true)
            report.set(project.layout.buildDirectory.file("reports/obhijatra/forbidden-api-$variant.txt"))
            configure()
        }.get()

    private fun manifestTask(project: Project, list: String?, manifest: String): ManifestRulesTask {
        val folder = temporary.newFolder()
        val manifestFile = File(folder, "AndroidManifest.xml").apply { writeText(manifest) }
        val listFile = list?.let { File(folder, "exported-components.md").apply { writeText(it) } }
        return project.tasks.register("manifestRulesDebug", ManifestRulesTask::class.java) {
            mergedManifest.set(manifestFile)
            listFile?.let { exportedList.from(it) }
            module.set(APP)
            buildType.set("debug")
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

        /** A merged manifest shaped like today's app: the launcher activity only, with taskAffinity="". */
        val MANIFEST = """
            |<?xml version="1.0" encoding="utf-8"?>
            |<manifest xmlns:android="http://schemas.android.com/apk/res/android" package="io.github.obhijatra.app.debug">
            |    <application>
            |        <activity android:name="io.github.obhijatra.app.MainActivity" android:exported="true" android:taskAffinity="">
            |            <intent-filter>
            |                <action android:name="android.intent.action.MAIN" />
            |                <category android:name="android.intent.category.LAUNCHER" />
            |            </intent-filter>
            |        </activity>
            |    </application>
            |</manifest>
            |
        """.trimMargin()

        /** A small exported-components list (design 5.3 format) with the launcher row only. */
        val LIST = """
            |# Exported components (test copy)
            |
            |<!-- exported-components:begin -->
            || Module | Build types | Kind | Component | Permissions | Actions | Categories | Data | Why |
            ||---|---|---|---|---|---|---|---|---|
            || android/app | all | activity | io.github.obhijatra.app.MainActivity | - | android.intent.action.MAIN | android.intent.category.LAUNCHER | - | The launcher icon. |
            |<!-- exported-components:end -->
            |
        """.trimMargin()
    }
}
