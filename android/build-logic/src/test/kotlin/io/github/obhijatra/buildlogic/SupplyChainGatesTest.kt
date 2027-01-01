// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import java.io.File
import org.gradle.api.GradleException
import org.gradle.api.Plugin
import org.gradle.api.Project
import org.gradle.api.artifacts.ExternalModuleDependency
import org.gradle.api.artifacts.ModuleDependency
import org.gradle.api.attributes.Usage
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
 * A made-up plugin for the com.android.test trap. It must not share FakeBannedPlugin's class: Gradle treats two
 * plugin IDs with the same class as the same plugin, so the banned-plugin rule would fire instead.
 */
class FakeUnwiredAndroidPlugin : Plugin<Project> {
    override fun apply(target: Project) = Unit
}

/**
 * Seeded traps for the supply-chain gates (Wave 1 step 2). Every library here is made up and lives in a
 * temporary folder; ODK's group is used only with made-up names, so nothing here is JavaRosa.
 */
class SupplyChainGatesTest {
    @get:Rule
    val temporary = TemporaryFolder()

    private lateinit var repository: File
    private lateinit var root: Project
    private lateinit var engine: Project
    private lateinit var consumer: Project

    @Before
    fun fixtures() {
        repository = temporary.newFolder("repo")
        pom("org.getodk", "engine-fixture", "0.9")
        pom("org.getodk", "engine-fixture", "1.0")
        pom("org.getodk", "engine-fixture", "2.0")
        pom("org.opendatakit", "old-engine-fixture", "1.0")
        pom("fixture", "kage-like", "1.0", BC to "bcprov-jdk15to18" to "1.86")
        pom(BC, "bcprov-jdk18on", "1.86")
        pom(BC, "bcprov-jdk18on", "1.87")
        pom(BC, "bcprov-ext-jdk18on", "1.87")
        // The version list Gradle reads to resolve a version range.
        File(repository, "org/getodk/engine-fixture/maven-metadata.xml").writeText(
            "<metadata><groupId>org.getodk</groupId><artifactId>engine-fixture</artifactId>" +
                "<versioning><versions><version>0.9</version><version>1.0</version><version>2.0</version>" +
                "</versions></versioning></metadata>\n"
        )

        val rootDir = temporary.newFolder("build")
        root = ProjectBuilder.builder().withName("root").withProjectDir(rootDir).build()
        val engineParent = child(root, "engine", File(rootDir, "engine"))
        engine = child(engineParent, "javarosa", File(rootDir, "engine/javarosa"))
        consumer = child(root, "consumer", File(rootDir, "consumer"))
        for (project in listOf(engine, consumer)) {
            project.pluginManager.apply("java-library")
            project.repositories.maven { setUrl(repository.toURI()) }
        }
    }

    // ---- Facts and classpath names

    @Test
    fun factsSurviveTheTextRoundTrip() {
        val facts = Facts(
            inspected = listOf("compileClasspath", "debugRuntimeClasspath"),
            components = listOf(Component("compileClasspath", "g", "n", "1.0", forced = true, byRule = false)),
            edges = listOf(
                Edge("compileClasspath", "g", "n", false, "1.0", "1.0", "", listOf("[2.0,3.0)", "0.1"), "1.0"),
                Edge("compileClasspath", "g", "m", true, "", "", "", emptyList(), "")
            ),
            declared = listOf(
                Declared("implementation", "org.getodk", "engine-fixture", "constraint"),
                Declared("implementation", "*", "engine-fixture", Facts.EXCLUDE)
            ),
            fileDependencies = listOf("implementation"),
            swaps = listOf(Swap("runtimeClasspath", "org.getodk", "engine-fixture", "fixture:fork:1.0")),
            foreign = listOf(Foreign("debugRuntimeClasspath", "project :made-up", ":made-up")),
            projects = listOf(ProjectNode("runtimeClasspath", ":engine:javarosa")),
            prebuilt = listOf(Prebuilt("default", "libs/vendor.jar")),
            fixtures = listOf(Fixtures("runtimeClasspath", ":engine:javarosa"))
        )
        assertEquals(facts, Facts.parse(facts.toLines()))
    }

    @Test
    fun trapUnreadableFactLineStops() {
        expectFailure("unreadable fact line") { Facts.parse(listOf("component\tonly-two-fields")) }
    }

    @Test
    fun classpathsAreFoundByNameAndOnlyTestRuntimesStayOutOfTheLicenceInput() {
        listOf(
            "compileClasspath",
            "debugCompileClasspath",
            "gatetrapUnitTestCompileClasspath",
            "integrationCompileClasspath"
        )
            .forEach { assertTrue(it, Classpaths.isCompile(it) && Classpaths.isInspected(it)) }
        listOf("kotlinCompilerClasspath", "annotationProcessor", "lintChecks", "jvmTestCompileClasspathForLint")
            .forEach { assertTrue(it, !Classpaths.isInspected(it)) }
        listOf("debugRuntimeClasspath", "releaseRuntimeClasspath", "benchmarkRuntimeClasspath", "coreLibraryDesugaring")
            .forEach { assertTrue(it, Classpaths.isInspected(it) && Classpaths.ships(it)) }
        listOf("debugUnitTestRuntimeClasspath", "debugAndroidTestRuntimeClasspath", "testRuntimeClasspath")
            .forEach { assertTrue(it, Classpaths.isRuntime(it) && !Classpaths.ships(it)) }
        listOf(
            "annotationProcessor",
            "debugAnnotationProcessorClasspath",
            "kaptDebug",
            "kaptClasspath_kaptDebugKotlin",
            "kspDebugKotlinProcessorClasspath",
            "kotlinCompilerPluginClasspathDebug",
            "kotlinCompilerClasspath",
            "kotlinBuildToolsApiClasspath",
            "kotlinKaptWorkerDependencies"
        ).forEach { assertTrue(it, Classpaths.runsCode(it)) }
        listOf("debugRuntimeClasspath", "androidJdkImage", "lintChecks", "jvmTestCompileClasspathForLint")
            .forEach { assertTrue(it, !Classpaths.runsCode(it)) }
    }

    // ---- Bouncy Castle

    @Test
    fun oldBouncyCastleNamesMoveToTheJdk18onFamilyAtTheAskedVersion() {
        assertEquals("$BC:bcprov-jdk18on:1.86", BouncyCastle.replacement(BC, "bcprov-jdk15to18", "1.86"))
        assertEquals("$BC:bcpkix-jdk18on:1.70", BouncyCastle.replacement(BC, "bcpkix-jdk15on", "1.70"))
        assertEquals(null, BouncyCastle.replacement(BC, "bcprov-jdk18on", "1.87"))
        assertEquals(null, BouncyCastle.replacement("fixture", "bcprov-jdk15to18", "1.86"))
        expectFailure(BouncyCastle.CODE) { BouncyCastle.replacement(BC, "bcprov-jdk15on", "") }
    }

    @Test
    fun trapKageLikeLibraryEndsWithOneBouncyCastle() {
        consumer.configurations.matching { Classpaths.isInspected(it.name) }.configureEach {
            BouncyCastle.substituteIn(this)
        }
        consumer.dependencies.add("implementation", "fixture:kage-like:1.0")
        consumer.dependencies.add("implementation", "$BC:bcprov-jdk18on:1.87")
        val facts = facts(consumer)
        val bouncyCastle = facts.components.filter { it.group == BC && it.configuration == "runtimeClasspath" }
        assertEquals(listOf("$BC:bcprov-jdk18on:1.87"), bouncyCastle.map { it.coordinate })
        assertEquals(emptyList<String>(), BouncyCastle.problems(facts))
    }

    @Test
    fun trapOldBouncyCastleInTheDesugaringConfigurationIsMovedWhereAgpReadsIt() {
        root.pluginManager.apply(GatesPlugin::class.java)
        consumer.configurations.register(Classpaths.DESUGARING) // registered by AGP's plugin, after the gates
        consumer.dependencies.add(Classpaths.DESUGARING, "$BC:bcprov-jdk15to18:1.87")
        val desugaring = facts(consumer).components.filter { it.configuration == Classpaths.DESUGARING }
        assertEquals(listOf("$BC:bcprov-jdk18on:1.87"), desugaring.map { it.coordinate })
    }

    @Test
    fun trapResolutionRuleOnTheDesugaringConfigurationIsSeen() {
        root.pluginManager.apply(GatesPlugin::class.java)
        val desugaring = consumer.configurations.register(Classpaths.DESUGARING).get()
        desugaring.resolutionStrategy.eachDependency { if ("org.getodk" == requested.group) useVersion("2.0") }
        consumer.dependencies.add(Classpaths.DESUGARING, "org.getodk:engine-fixture:1.0")
        assertHas(pin(consumer), "coreLibraryDesugaring org.getodk:engine-fixture:2.0 was chosen by a resolution rule")
    }

    @Test
    fun trapOldBouncyCastleWithNoJdk18onEquivalentFailsLoudly() {
        consumer.configurations.matching { Classpaths.isInspected(it.name) }.configureEach {
            BouncyCastle.substituteIn(this)
        }
        consumer.dependencies.add("implementation", "$BC:bcprov-jdk14:1.0")
        expectFailure(Facts.CANNOT_RESOLVE, "bcprov-jdk18on:1.0") { facts(consumer) }
    }

    @Test
    fun trapAnyOtherBouncyCastleArtefactIsRefused() {
        consumer.dependencies.add("implementation", "$BC:bcprov-ext-jdk18on:1.87")
        assertEquals(
            listOf("compileClasspath $BC:bcprov-ext-jdk18on:1.87", "runtimeClasspath $BC:bcprov-ext-jdk18on:1.87"),
            BouncyCastle.problems(facts(consumer)).filter { !it.startsWith("test") }
        )
    }

    @Test
    fun trapLegacyBouncyCastleGroupIsRefused() {
        pom("bouncycastle", "bcprov-jdk14", "138")
        consumer.dependencies.add("implementation", "bouncycastle:bcprov-jdk14:138")
        assertHas(BouncyCastle.problems(facts(consumer)), "runtimeClasspath bouncycastle:bcprov-jdk14:138")
    }

    // ---- Resolved engine boundary (T1-T6 of the step 2 design)

    @Test
    fun trapEngineApiLeaksJavaRosaToAnotherProject() { // T1
        engine.dependencies.add("api", "org.getodk:engine-fixture:1.0")
        consumer.dependencies.add("implementation", engineProject())
        assertHas(boundary(), ":consumer compileClasspath has org.getodk:engine-fixture:1.0")
    }

    @Test
    fun engineImplementationKeepsJavaRosaOffOtherCompileClasspaths() { // T2
        engine.dependencies.add("implementation", "org.getodk:engine-fixture:1.0")
        consumer.dependencies.add("implementation", engineProject())
        assertEquals(emptyList<String>(), boundary())
        assertTrue(
            facts(consumer).components.any { it.configuration == "runtimeClasspath" && it.name == "engine-fixture" }
        )
    }

    @Test
    fun trapRuntimeVariantOnACompileOnlyDependencyIsCaught() { // T3
        engine.dependencies.add("implementation", "org.getodk:engine-fixture:1.0")
        val dependency = consumer.dependencies.add("compileOnly", engineProject()) as ModuleDependency
        dependency.attributes {
            attribute(Usage.USAGE_ATTRIBUTE, consumer.objects.named(Usage::class.java, Usage.JAVA_RUNTIME))
        }
        assertHas(boundary(), ":consumer compileClasspath has org.getodk:engine-fixture:1.0")
    }

    @Test
    fun trapCustomSourceSetIsFoundByName() { // T4
        consumer.extensions.getByType(SourceSetContainer::class.java).create("integration")
        consumer.dependencies.add("integrationImplementation", "org.getodk:engine-fixture:1.0")
        val problems = boundary()
        assertHas(problems, ":consumer integrationCompileClasspath has org.getodk:engine-fixture:1.0")
        assertHas(problems, ":consumer integrationImplementation declares a dependency on org.getodk:engine-fixture")
    }

    @Test
    fun trapDirectRuntimeDependencyOnAnOdkLibraryIsCaught() { // T5
        consumer.dependencies.add("runtimeOnly", "org.opendatakit:old-engine-fixture:1.0")
        val problems = boundary()
        assertHas(problems, ":consumer runtimeClasspath asks directly for org.opendatakit:old-engine-fixture")
        assertHas(problems, ":consumer runtimeOnly declares a dependency on org.opendatakit:old-engine-fixture")
    }

    @Test
    fun trapOdkSubgroupIsCaught() {
        pom("org.getodk.sub", "sub-fixture", "1.0")
        consumer.dependencies.add("implementation", "org.getodk.sub:sub-fixture:1.0")
        assertHas(boundary(), ":consumer compileClasspath has org.getodk.sub:sub-fixture:1.0")
    }

    @Test
    fun trapConstraintOnAnOdkLibraryIsCaught() {
        consumer.dependencies.constraints.add("implementation", "org.getodk:engine-fixture:2.0")
        assertHas(boundary(), ":consumer implementation declares a constraint on org.getodk:engine-fixture")
    }

    @Test
    fun trapFileDependencyIsCaughtInEveryProject() { // T6
        consumer.dependencies.add("implementation", consumer.files("libs/made-up.jar"))
        engine.dependencies.add("implementation", engine.files("libs/made-up.jar"))
        assertHas(EngineBoundary.fileProblems(":consumer", facts(consumer)), ":consumer implementation has a files()")
        assertHas(EngineBoundary.fileProblems(ENGINE, facts(engine)), "$ENGINE implementation has a files()")
    }

    @Test
    fun trapFileDependencyReachingAClasspathThroughAnotherConfigurationIsCaught() {
        val extra = consumer.configurations.dependencyScope("extraJars").get()
        consumer.configurations.getByName("runtimeOnly").extendsFrom(extra)
        consumer.dependencies.add("extraJars", consumer.fileTree("libs"))
        assertHas(EngineBoundary.fileProblems(":consumer", facts(consumer)), ":consumer extraJars has a files()")
    }

    @Test
    fun trapFileDependencyOnAConsumableVariantIsCaught() {
        // Another project that depends on :consumer would get this jar without it being on :consumer's classpaths.
        val opaque = consumer.configurations.dependencyScope("opaque").get()
        consumer.configurations.getByName("runtimeElements").extendsFrom(opaque)
        consumer.dependencies.add("opaque", consumer.files("libs/opaque.jar"))
        assertHas(EngineBoundary.fileProblems(":consumer", facts(consumer)), ":consumer opaque has a files()")
    }

    @Test
    fun trapFileDependencyOnAnAnnotationProcessorIsCaught() {
        consumer.dependencies.add("annotationProcessor", consumer.files("libs/processor.jar"))
        assertHas(
            EngineBoundary.fileProblems(":consumer", facts(consumer)),
            ":consumer annotationProcessor has a files()"
        )
    }

    @Test
    fun trapExcludingOdkLibrariesIsCaught() {
        consumer.configurations.getByName("implementation").exclude(mapOf("group" to "org.getodk"))
        val dependency = consumer.dependencies.add("runtimeOnly", engineProject()) as ModuleDependency
        dependency.exclude(mapOf("module" to "engine-fixture"))
        val problems = boundary()
        assertHas(problems, ":consumer implementation declares an exclude rule on org.getodk:*")
        assertHas(problems, ":consumer runtimeOnly declares an exclude rule on *:engine-fixture (name the group")
    }

    @Test
    fun trapPrebuiltJarPublishedByAModuleIsCaught() {
        // The old "import .JAR/.AAR package" module: no plugin, one configuration that hands out a vendor jar.
        val vendor = child(root, "vendor", File(root.projectDir, "vendor"))
        vendor.configurations.maybeCreate("default")
        vendor.artifacts.add("default", vendor.file("libs/vendor.jar"))
        assertHas(EngineBoundary.fileProblems(":vendor", facts(vendor)), ":vendor default publishes libs/vendor.jar")
    }

    @Test
    fun aFileDependencyNoClasspathReadsIsNotReported() {
        // Made as AGP 9.5.3 makes androidJdkImage (the Android SDK's own system image for the compiler): registered,
        // and not consumable.
        consumer.configurations.register("toolImage") { isCanBeConsumed = false }
        consumer.dependencies.add("toolImage", consumer.files("sdk/made-up-image.jar"))
        assertEquals(emptyList<String>(), EngineBoundary.fileProblems(":consumer", facts(consumer)))
    }

    @Test
    fun theEngineItselfMayUseOdkLibraries() {
        pinEngine("1.0")
        assertEquals(emptyList<String>(), EngineBoundary.problems(ENGINE, facts(engine)))
    }

    // ---- JavaRosa pin

    @Test
    fun strictPinPasses() {
        pinEngine("1.0")
        assertEquals(emptyList<String>(), pin(engine))
    }

    @Test
    fun trapPlainVersionIsNotAPin() {
        engine.dependencies.add("implementation", "org.getodk:engine-fixture:1.0")
        assertHas(pin(engine), "is not pinned with strictly(\"1.0\")")
    }

    @Test
    fun trapRangeIsNotAPin() {
        pinEngine("[1.0,2.0)")
        assertHas(pin(engine), "is not pinned with strictly(\"1.0\") (strictly: '[1.0,2.0)')")
    }

    @Test
    fun trapResolutionRuleOverridingThePinIsCaught() {
        pinEngine("1.0")
        engine.configurations.matching { Classpaths.isInspected(it.name) }.configureEach {
            resolutionStrategy.eachDependency { if ("org.getodk" == requested.group) useVersion("2.0") }
        }
        val problems = pin(engine)
        assertHas(problems, "resolved to 2.0, not 1.0")
        assertHas(problems, "org.getodk:engine-fixture:2.0 was chosen by a resolution rule")
    }

    @Test
    fun trapPinOnAVersionOtherThanTheExpectedOneIsCaught() {
        pinEngine("1.0")
        val problems = JavaRosaPin.problems(ENGINE, facts(engine), "0.9", ALLOWED)
        assertHas(problems, "is not pinned with strictly(\"0.9\")")
        assertHas(problems, "org.getodk:engine-fixture:1.0 is not the pinned version 0.9")
    }

    @Test
    fun trapExpectedVersionOutsideTheCatalogueIsRefused() {
        pinEngine("2.0")
        assertHas(JavaRosaPin.problems(ENGINE, facts(engine), "2.0", ALLOWED), "is not one of the allowed")
        assertHas(JavaRosaPin.problems(ENGINE, facts(engine), null, emptyList()), "no allowed JavaRosa versions")
    }

    @Test
    fun trapEngineWithoutAnOdkDependencyCannotBeChecked() {
        assertHas(pin(engine), "$ENGINE compileClasspath has no direct dependency on ODK's libraries")
    }

    @Test
    fun lockedStrictPinPasses() {
        pinEngine("1.0")
        val locked = setOf("compileClasspath", "runtimeClasspath", "testCompileClasspath", "testRuntimeClasspath")
        File(engine.projectDir, "gradle.lockfile").writeText(
            "org.getodk:engine-fixture:1.0=${locked.sorted().joinToString(",")}\nempty=\n"
        )
        engine.configurations.matching { it.name in locked }.configureEach {
            resolutionStrategy.activateDependencyLocking()
        }
        val facts = facts(engine)
        assertTrue("the lock must show as a constraint", facts.edges.any { it.constraint && it.group == "org.getodk" })
        assertEquals(emptyList<String>(), JavaRosaPin.problems(ENGINE, facts, null, ALLOWED))
    }

    @Test
    fun trapAnotherProjectForcingTheShippedVersionIsCaught() {
        consumer.dependencies.add("runtimeOnly", "org.getodk:engine-fixture:1.0")
        consumer.configurations.matching { it.name == "runtimeClasspath" }.configureEach {
            resolutionStrategy.force("org.getodk:engine-fixture:2.0")
        }
        val problems = pin(consumer)
        assertHas(problems, ":consumer runtimeClasspath org.getodk:engine-fixture:2.0 was forced")
        assertHas(problems, ":consumer runtimeClasspath org.getodk:engine-fixture:2.0 is not the pinned version 1.0")
    }

    @Test
    fun trapJavaRosaSwappedForAnotherLibraryIsCaught() {
        pom("fixture", "fork", "1.0")
        pinEngine("1.0")
        consumer.dependencies.add("implementation", engineProject())
        for (project in listOf(engine, consumer)) {
            project.configurations.matching { Classpaths.isInspected(it.name) }.configureEach {
                resolutionStrategy.eachDependency { if ("org.getodk" == requested.group) useTarget("fixture:fork:1.0") }
            }
        }
        val swapped = "asks for org.getodk:engine-fixture but gets fixture:fork:1.0 instead"
        assertHas(pin(consumer), ":consumer runtimeClasspath $swapped")
        assertHas(pin(engine), "$ENGINE compileClasspath $swapped")
    }

    @Test
    fun engineShippedWithItsJavaRosaPasses() {
        pinEngine("1.0")
        consumer.dependencies.add("runtimeOnly", engineProject())
        assertEquals(emptyList<String>(), pin(consumer))
    }

    @Test
    fun trapEngineShippedWithoutJavaRosaIsCaught() {
        pinEngine("1.0")
        val dependency = consumer.dependencies.add("runtimeOnly", engineProject()) as ModuleDependency
        dependency.isTransitive = false
        assertHas(pin(consumer), ":consumer runtimeClasspath has $ENGINE but not JavaRosa at 1.0")
    }

    @Test
    fun projectsWithoutOdkLibrariesNeedNoCatalogue() {
        assertEquals(emptyList<String>(), JavaRosaPin.problems(":consumer", facts(consumer), null, emptyList()))
    }

    // ---- Google-free on every inspected classpath

    @Test
    fun trapBannedLibraryOnATestClasspathIsCaught() {
        pom("com.google.firebase", "firebase-made-up", "1.0")
        consumer.dependencies.add("testImplementation", "com.google.firebase:firebase-made-up:1.0")
        assertEquals(
            listOf(
                "testCompileClasspath com.google.firebase:firebase-made-up:1.0",
                "testRuntimeClasspath com.google.firebase:firebase-made-up:1.0"
            ),
            GoogleFree.problems(facts(consumer))
        )
    }

    // ---- The plugin: wiring, coverage and a whole gate run

    @Test
    fun pluginRegistersEveryGateInEveryProjectAndRunsThemBeforeCompiling() {
        consumer.tasks.register("preBuild") // Android's first task in every variant
        root.pluginManager.apply(GatesPlugin::class.java)
        for (project in listOf(root, engine, consumer)) {
            (Gates.REPORTS.keys + GatesPlugin.ALL_GATES).forEach {
                assertTrue("${project.path} $it", project.tasks.findByName(it) != null)
            }
        }
        for (hook in listOf("preBuild", "compileJava", "compileTestJava", "classes", "check")) {
            val before = consumer.tasks.getByName(hook).taskDependencies.getDependencies(null).map { it.name }
            assertTrue("$hook: $before", before.containsAll(Gates.REPORTS.keys))
        }
    }

    @Test
    fun everyGateKnowsTheClasspathsItMustSee() {
        root.pluginManager.apply(GatesPlugin::class.java)
        for (gate in Gates.REPORTS.keys) {
            for ((project, floor) in listOf(engine to Coverage.JVM_FLOOR, consumer to Coverage.JVM_FLOOR)) {
                val task = project.tasks.getByName(gate) as SupplyChainGateTask
                assertEquals("${project.path} $gate", floor, task.requiredClasspaths.get())
            }
        }
    }

    @Test
    fun trapGoogleFreeGateRunFailsWithTheNamedError() {
        pom("com.google.firebase", "firebase-made-up", "1.0")
        root.pluginManager.apply(GatesPlugin::class.java)
        consumer.dependencies.add("testImplementation", "com.google.firebase:firebase-made-up:1.0")
        expectFailure("Google-free gate FAILED", "testRuntimeClasspath com.google.firebase:firebase-made-up:1.0") {
            runGate(consumer, Gates.GOOGLE_FREE)
        }
    }

    @Test
    fun trapBouncyCastleGateRunFailsWithTheNamedError() {
        root.pluginManager.apply(GatesPlugin::class.java)
        consumer.dependencies.add("implementation", "$BC:bcprov-ext-jdk18on:1.87")
        expectFailure(BouncyCastle.CODE, "runtimeClasspath $BC:bcprov-ext-jdk18on:1.87") {
            runGate(consumer, Gates.BOUNCY_CASTLE)
        }
    }

    @Test
    fun trapFileDependencyGateRunFailsWithTheNamedError() {
        root.pluginManager.apply(GatesPlugin::class.java)
        consumer.dependencies.add("implementation", consumer.files("libs/made-up.jar"))
        expectFailure(EngineBoundary.FILE_CODE, ":consumer implementation has a files()") {
            runGate(consumer, Gates.ENGINE_BOUNDARY)
        }
    }

    @Test
    fun trapGateRunFailsWithTheNamedError() {
        root.pluginManager.apply(GatesPlugin::class.java)
        engine.dependencies.add("api", "org.getodk:engine-fixture:1.0")
        consumer.dependencies.add("implementation", engineProject())
        expectFailure(EngineBoundary.CODE, ":consumer compileClasspath has org.getodk:engine-fixture:1.0") {
            runGate(consumer, Gates.ENGINE_BOUNDARY)
        }
    }

    @Test
    fun gateRunWritesTheReportOfEveryInspectedClasspath() {
        root.pluginManager.apply(GatesPlugin::class.java)
        runGate(consumer, Gates.BOUNCY_CASTLE)
        val report =
            File(consumer.layout.buildDirectory.get().asFile, "reports/obhijatra/bouncy-castle-gate.txt").readText()
        Coverage.JVM_FLOOR.forEach { assertTrue(report, report.contains("  $it: ")) }
    }

    @Test
    fun trapSourcesWithNoCoveredPluginAreACoverageGap() {
        val stray = child(root, "stray", File(root.projectDir, "stray"))
        File(stray.projectDir, "src/main/kotlin").mkdirs()
        root.pluginManager.apply(GatesPlugin::class.java)
        expectFailure(Coverage.CODE, ":stray has a src folder") { runGate(stray, Gates.GOOGLE_FREE) }
    }

    @Test
    fun trapUnwiredAndroidPluginIsACoverageGap() {
        val benchmark = child(root, "benchmark", File(root.projectDir, "benchmark"))
        root.pluginManager.apply(GatesPlugin::class.java)
        benchmark.pluginManager.apply("com.android.test") // a made-up stand-in, see the test resources
        expectFailure(Coverage.CODE, ":benchmark applies com.android.test") { runGate(benchmark, Gates.JAVAROSA_PIN) }
    }

    @Test
    fun trapMissingFloorClasspathIsACoverageGap() {
        val failure =
            Gates.failure(
                "googleFreeGate",
                ":app",
                Coverage.gaps(Coverage.ANDROID_FLOOR, emptyList(), Facts()),
                emptyList()
            )
        assertTrue(
            failure,
            failure!!.startsWith(Coverage.CODE) && failure.contains("debugRuntimeClasspath was not inspected")
        )
    }

    @Test
    fun trapIncludedBuildOtherThanBuildLogicIsACoverageGap() {
        // ProjectBuilder cannot include a build; tools/ci/gate_traps.sh's included-build trap covers the wiring.
        val buildLogic = File(root.rootDir, "build-logic")
        val builds = listOf("build-logic" to buildLogic, "made-up" to File(root.rootDir, "vendor/made-up"))
        val problems = Coverage.includedBuildProblems(builds, buildLogic)
        assertEquals(1, problems.size)
        assertHas(problems, "the included build 'made-up'")
    }

    @Test
    fun foreignFactIsReportedAsACoverageGap() {
        // How Facts.ofGraph finds a project of another build is covered by gate_traps.sh's included-build trap.
        val facts = Facts(foreign = listOf(Foreign("debugRuntimeClasspath", "project :made-up", ":made-up")))
        val gaps = Coverage.gaps(emptyList(), emptyList(), facts)
        val failure = Gates.failure("googleFreeGate", ":app", gaps, emptyList())
        val expected = "debugRuntimeClasspath has project :made-up from the build :made-up, which has no gates"
        assertTrue(failure, failure!!.startsWith(Coverage.CODE) && failure.contains(expected))
    }

    @Test
    fun trapTestFixturesInWhatIsShipped() {
        engine.pluginManager.apply("java-test-fixtures")
        val careless = child(root, "careless", File(root.projectDir, "careless"))
        careless.pluginManager.apply("java-library")

        fun gapsWithFixturesIn(project: Project, configuration: String): List<String> {
            project.dependencies.add("implementation", engineProject())
            project.dependencies.add(configuration, project.dependencies.testFixtures(engineProject()))
            return Coverage.gaps(emptyList(), emptyList(), facts(project))
        }

        assertEquals(emptyList<String>(), gapsWithFixturesIn(consumer, "testImplementation"))
        val gaps = gapsWithFixturesIn(careless, "runtimeOnly")
        assertEquals(gaps.toString(), 1, gaps.size)
        assertHas(gaps, "runtimeClasspath has the test fixtures of $ENGINE, which are for tests only")
    }

    @Test
    fun trapMissingEngineProjectIsACoverageGap() {
        val lonely = ProjectBuilder.builder().withProjectDir(temporary.newFolder("lonely")).build()
        assertHas(Coverage.problems(lonely), "the engine project $ENGINE is missing")
        assertEquals(emptyList<String>(), Coverage.problems(root))
    }

    // ---- Helpers

    private fun child(parent: Project, name: String, dir: File): Project {
        dir.mkdirs()
        return ProjectBuilder.builder().withName(name).withParent(parent).withProjectDir(dir).build()
    }

    private fun engineProject() = consumer.dependencies.project(mapOf("path" to ENGINE))

    private fun pinEngine(version: String) {
        val dependency = engine.dependencies.create("org.getodk:engine-fixture") as ExternalModuleDependency
        dependency.version { strictly(version) }
        engine.configurations.getByName("implementation").dependencies.add(dependency)
    }

    private fun facts(project: Project) = Facts.parse(Facts.collect(project))

    private fun boundary() = EngineBoundary.problems(":consumer", facts(consumer))

    private fun pin(project: Project) = JavaRosaPin.problems(project.path, facts(project), null, ALLOWED)

    private fun runGate(project: Project, gate: String) {
        val task = project.tasks.getByName(gate) as SupplyChainGateTask
        task.run()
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

    private fun pom(
        group: String,
        name: String,
        version: String,
        dependency: Pair<Pair<String, String>, String>? = null
    ) {
        val folder = File(repository, "${group.replace('.', '/')}/$name/$version").apply { mkdirs() }
        val dependencies = dependency?.let { (module, v) ->
            "<dependencies><dependency><groupId>${module.first}</groupId><artifactId>${module.second}</artifactId>" +
                "<version>$v</version></dependency></dependencies>"
        } ?: ""
        File(folder, "$name-$version.pom").writeText(
            "<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<project xmlns=\"http://maven.apache.org/POM/4.0.0\">" +
                "<modelVersion>4.0.0</modelVersion><groupId>$group</groupId><artifactId>$name</artifactId>" +
                "<version>$version</version><packaging>pom</packaging>$dependencies</project>\n"
        )
    }

    private companion object {
        const val BC = "org.bouncycastle"
        const val ENGINE = EngineBoundary.ENGINE_PROJECT
        val ALLOWED = listOf("1.0", "0.9")
    }
}
