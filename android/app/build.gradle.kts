import com.android.build.api.artifact.ScopedArtifact
import com.android.build.api.variant.HostTestBuilder
import com.android.build.api.variant.ScopedArtifacts
import com.android.tools.r8.Diagnostic
import com.android.tools.r8.DiagnosticsHandler
import com.android.tools.r8.DiagnosticsLevel
import com.android.tools.r8.diagnostic.MissingDefinitionsDiagnostic
import com.android.tools.r8.tracereferences.TraceReferences
import com.android.tools.r8.tracereferences.TraceReferencesCommand
import com.android.tools.r8.tracereferences.TraceReferencesKeepRules
import java.util.zip.ZipFile
import org.gradle.api.artifacts.component.ModuleComponentIdentifier

plugins {
    alias(libs.plugins.android.application)
    alias(libs.plugins.kotlin.compose)
}

// Seeded traps for the build's gates (android/build-logic; Wave 1 step 2: the supply-chain gates, the
// forbidden-API gate and the manifest rules). Only CI sets -Pobhijatra.trap.variant (tools/ci/gate_traps.sh);
// it adds a made-up build type, `gatetrap`, that normal builds never have, so CI can prove the gates cover a
// build type they have never seen, and catch what each mode adds. A trap can only add to a build; nothing
// here switches a gate off.
val gateTrapModes = listOf(
    "plain", "boundary", "pin", "swap", "bouncyCastle", "desugar", "forbiddenApi", "manifest", "debuggable"
)
val gateTrap: String? = providers.gradleProperty("obhijatra.trap.variant").orNull
if (gateTrap != null && gateTrap !in gateTrapModes) {
    throw GradleException(
        "OBHIJATRA_TRAP_REFUSED: -Pobhijatra.trap.variant=$gateTrap is not one of ${gateTrapModes.joinToString()}."
    )
}

val emulator = providers.gradleProperty("obhijatra.emulator").orNull == "true"

/** Which build the tests on an emulator are for: "debug", or "shrunk", the app as people get it. */
val triedBuild: String = providers.gradleProperty("obhijatra.test.build").getOrElse("debug")
if (triedBuild !in listOf("debug", "shrunk")) {
    throw GradleException("-Pobhijatra.test.build=$triedBuild is neither debug nor shrunk.")
}

android {
    namespace = "io.github.obhijatra.app"
    // Android 17 SDK, minor release 1 (37.1): Compose 1.13 (BOM 2026.12.00) needs at least 37.1.
    compileSdk {
        version = release(37) {
            minorApiLevel = 1
        }
    }

    defaultConfig {
        applicationId = "io.github.obhijatra.app"
        // Android 10 and newer (ADR-18).
        minSdk = 29
        targetSdk = 37
        versionCode = 1
        // Servers name the oldest version that may begin new records; what follows the numbers does not count there.
        versionName = "0.1.0-pre-alpha"
        // Phones only: 64-bit and 32-bit ARM. CI's emulator is a PC and gets its own processor type with
        // -Pobhijatra.emulator=true; such a build is never released (tools/apkcheck refuses other types).
        ndk {
            abiFilters += listOf("arm64-v8a", "armeabi-v7a")
            if (emulator) abiFilters += "x86_64"
        }
        testInstrumentationRunner = "androidx.test.runner.AndroidJUnitRunner"
    }

    buildTypes {
        debug {
            // Test builds install beside a real one and are the only builds sent to Firebase Test Lab.
            applicationIdSuffix = ".debug"
            buildConfigField("boolean", "SERVER_ON_THIS_PHONE", "true")
        }
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"))
            // Whether the app speaks without encryption to a server that answers as this phone itself.
            buildConfigField("boolean", "SERVER_ON_THIS_PHONE", "false")
        }
        // The app as people get it, for the emulator: R8 has left out what it takes for useless and has renamed the
        // rest. Only what it takes to try it is different: its ID and its name, so that nobody mistakes it for the
        // real one, a key that every computer makes for itself, and a server on the computer that holds the phone.
        create("shrunk") {
            initWith(getByName("release"))
            applicationIdSuffix = ".shrunk"
            signingConfig = signingConfigs.getByName("debug")
            buildConfigField("boolean", "SERVER_ON_THIS_PHONE", "true")
            // The other modules have no such build type.
            matchingFallbacks += "release"
            testProguardFiles("src/androidTest/rules.pro")
        }
        if (gateTrap != null) {
            create("gatetrap") {
                initWith(getByName("debug"))
                applicationIdSuffix = ".gatetrap"
                // Library modules have no gatetrap build type; use their debug one.
                matchingFallbacks += "debug"
                // Like step 5's benchmark, gatetrap is not debuggable, so the manifest rules treat it as they treat
                // release; only the "debuggable" trap makes it debuggable, and only the "manifest" trap profileable.
                isDebuggable = gateTrap == "debuggable"
                isProfileable = gateTrap == "manifest"
            }
        }
    }

    testBuildType = triedBuild
    // The name of test builds and their rule about encryption.
    sourceSets.getByName("shrunk").res.directories.add("src/debug/res")

    androidResources {
        // Libraries bring their few words in some eighty languages.
        localeFilters += listOf("en", "bn")
    }

    // Seeded traps for the forbidden-API gate and the manifest rules, in the gatetrap build type only.
    if (gateTrap == "forbiddenApi") {
        // An HttpURLConnection call (test plan TM-11): the forbidden-API gate must refuse it.
        sourceSets.maybeCreate("gatetrap").kotlin.srcDir("src/forbiddenApiTrap/kotlin")
    }
    if (gateTrap == "manifest") {
        // A manifest overlay with one item per manifest rule (see the file); with the build type's
        // profileable setting above, the manifest rules must name each one.
        sourceSets.maybeCreate("gatetrap").manifest.srcFile("src/manifestTrap/AndroidManifest.xml")
    }

    buildFeatures {
        compose = true
        // BuildConfig lets the unit test check that test builds never carry the real app ID.
        buildConfig = true
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    // What a person does with the app is written down once, for a made-up phone here and for an emulator.
    for (tests in listOf("test", "androidTest")) {
        sourceSets.getByName(tests).kotlin.directories.add("src/sharedTest/java")
        sourceSets.getByName(tests).resources.directories.add("src/sharedTest/resources")
    }

    testOptions {
        unitTests {
            isIncludeAndroidResources = true
        }
    }

    lint {
        abortOnError = true
        warningsAsErrors = false
        // The plain Kotlin modules too: Lint knows which of Java's methods an Android 10 phone lacks.
        checkDependencies = true
    }
}

dependencies {
    implementation(project(":capture"))
    implementation(project(":core:designsystem"))
    implementation(project(":core:network"))
    implementation(project(":core:strings"))
    implementation(project(":engine:api"))
    // Only there while the app runs: the app asks the facade for an engine and never sees which one it is.
    runtimeOnly(project(":engine:javarosa"))
    implementation(project(":feature:enrol"))
    implementation(project(":feature:formentry"))
    implementation(project(":feature:work"))
    implementation(project(":sync:android"))
    implementation(libs.androidx.activity.compose)
    implementation(libs.androidx.lifecycle.runtime.compose)
    implementation(libs.androidx.lifecycle.viewmodel.compose)
    implementation(libs.androidx.work.runtime)
    implementation(libs.kotlinx.coroutines.android)

    testImplementation(libs.junit)
    testImplementation(libs.robolectric)
    testImplementation(platform(libs.androidx.compose.bom))
    testImplementation(libs.androidx.compose.ui.test.junit4)
    testImplementation(libs.androidx.test.ext.junit)
    testImplementation(libs.androidx.work.testing)
    testImplementation(libs.kotlinx.coroutines.test)
    testImplementation(libs.roborazzi.core)
    testImplementation(libs.roborazzi.compose)
    testImplementation(testFixtures(project(":core:designsystem")))
    testImplementation(testFixtures(project(":sync:device")))

    androidTestImplementation(platform(libs.androidx.compose.bom))
    androidTestImplementation(libs.androidx.compose.ui.test.junit4)
    androidTestImplementation(libs.androidx.test.ext.junit)
    androidTestImplementation(libs.androidx.test.runner)
    androidTestImplementation(libs.androidx.test.uiautomator)
    androidTestImplementation(libs.kotlinx.coroutines.test)
    // For the people at the office, who work on the real server. The PC's SQLite stays out of the phone.
    val office = testFixtures(project(":sync:device")) as ModuleDependency
    androidTestImplementation(office.exclude(group = "org.xerial"))
    debugImplementation(libs.androidx.compose.ui.test.manifest)

    when (gateTrap) {
        // JavaRosa's runtime form on the trap's compile classpath: the boundary gate must refuse it.
        "boundary" -> "gatetrapCompileOnly"(project(":engine:javarosa")) {
            attributes { attribute(Usage.USAGE_ATTRIBUTE, objects.named<Usage>(Usage.JAVA_RUNTIME)) }
        }

        // The normal way in (runtime only); the rule below then changes the version that would ship.
        "pin" -> "gatetrapImplementation"(project(":engine:javarosa"))

        // The normal way in; the rule below then swaps JavaRosa for another library (one already verified here).
        "swap" -> "gatetrapImplementation"(project(":engine:javarosa"))

        // An older Bouncy Castle name, which must be moved to bcprov-jdk18on at the same version, also in the
        // desugaring configuration, which AGP turns into code inside the app.
        "bouncyCastle" -> {
            "gatetrapImplementation"("org.bouncycastle:bcprov-jdk15to18:1.87")
            "coreLibraryDesugaring"("org.bouncycastle:bcprov-jdk15to18:1.87")
        }

        // Any library in the desugaring configuration must reach the licence gate's input.
        "desugar" -> "coreLibraryDesugaring"(libs.junit)
    }
}

/** Copies the licence texts that must go out with the app from the top of the repository into its assets. */
abstract class CopyNotices : DefaultTask() {
    @get:InputFile
    @get:PathSensitive(PathSensitivity.NONE)
    abstract val notices: RegularFileProperty

    @get:OutputDirectory
    abstract val assets: DirectoryProperty

    @TaskAction
    fun copy() {
        notices.get().asFile.copyTo(assets.get().file("third-party-notices.txt").asFile, overwrite = true)
    }
}

/**
 * Writes into the assets which libraries are really inside the app that people get, with their versions and licences,
 * and after that the licence texts and notices that these libraries bring along, each once. The licences screen
 * shows it as it is.
 */
@CacheableTask
abstract class ListLibraries : DefaultTask() {
    /** The licence of each library as tools/licencegate found it: lines of "group:name:version licence". */
    @get:InputFile
    @get:PathSensitive(PathSensitivity.NONE)
    abstract val licences: RegularFileProperty

    @get:Input
    abstract val names: ListProperty<String>

    /** The libraries themselves, in the order of [names]. */
    @get:InputFiles
    @get:PathSensitive(PathSensitivity.NONE)
    abstract val files: ListProperty<File>

    /** The texts of those that bring none. */
    @get:InputFile
    @get:PathSensitive(PathSensitivity.NONE)
    abstract val notices: RegularFileProperty

    @get:OutputDirectory
    abstract val assets: DirectoryProperty

    private class Text(val words: String, val of: MutableSet<String> = sortedSetOf())

    @TaskAction
    fun write() {
        val licences = licences.get().asFile.readLines().filterNot { it.startsWith("#") || it.isBlank() }
            .associate { it.substringBefore(' ') to it.substringAfter(' ') }
        val unknown = names.get() - licences.keys
        if (names.get().isEmpty() || unknown.isNotEmpty()) {
            throw GradleException(
                "OBHIJATRA_LICENCES: app/licences.txt does not have the licence of $unknown. " +
                    "See android/tools/licences.py."
            )
        }
        val texts = linkedMapOf<String, Text>()
        val without = names.get().zip(files.get()).filter { (library, file) ->
            val own = textsIn(file)
            // The same text is broken into lines in many ways.
            for (it in own) texts.getOrPut(it.replace(Regex("\\s+"), " ")) { Text(it) }.of += library.split(':')[1]
            own.all(::isApache)
        }
        val known = notices.get().asFile.readText()
        for (library in without.map { it.first }) {
            val licence = licences.getValue(library)
            if (licence != "Apache-2.0" && "(${library.substringBeforeLast(':')})" !in known) {
                logger.warn("OBHIJATRA_LICENCE_TEXT: no text, neither in $library nor in the notices, for $licence.")
            }
        }
        val out = StringBuilder(heading("Libraries in this app"))
        // One library may come as several of its forms.
        val groups = names.get().distinct().groupBy { it.substringBefore(':') to licences.getValue(it) }
        for ((group, libraries) in groups) {
            out.appendLine(group.first)
            for (library in libraries) out.appendLine(library.substringAfter(':').replace(':', ' '))
            out.appendLine(group.second).appendLine()
        }
        for (text in texts.values) {
            out.append(heading(if (isApache(text.words)) "Apache License 2.0" else text.of.joinToString()))
            out.appendLine(text.words.trim('\n')).appendLine()
        }
        assets.get().file("third-party-libraries.txt").asFile.writeText(out.toString())
    }

    private fun textsIn(library: File): List<String> = ZipFile(library).use { zip ->
        zip.entries().asSequence().filter { !it.isDirectory && FILE.matches(it.name) }.sortedBy { it.name }
            .map { zip.getInputStream(it).reader().readText().replace("\r\n", "\n") }
            // Some end the text of this licence with how to use it, others do not.
            .map { if ("Apache License" in it) it.substringBefore("END OF TERMS AND CONDITIONS").trimEnd() else it }
            .toList()
    }

    private fun isApache(text: String) = "Apache License" in text && "TERMS AND CONDITIONS" in text

    private fun heading(name: String) = "$RULE\n$name\n$RULE\n"

    private companion object {
        val RULE = "=".repeat(80)
        val FILE = Regex("META-INF/(.*/)?[^/]*(LICEN[CS]E|NOTICE|COPYING)[^/]*", RegexOption.IGNORE_CASE)
    }
}

/**
 * Lets the tests try the shrunk app. They call parts of it that nothing else calls, and a library that both need is
 * only in the app, so R8 would leave out what they want. R8's own tool looks up what the tests name, and that is kept
 * besides what the app itself needs. It may still be renamed: the tests get the new names.
 */
@CacheableTask
abstract class KeepForTests : DefaultTask() {
    @get:Classpath
    abstract val testLibraries: ListProperty<RegularFile>

    @get:Classpath
    abstract val testFolders: ListProperty<Directory>

    @get:Classpath
    abstract val appLibraries: ListProperty<RegularFile>

    @get:Classpath
    abstract val appFolders: ListProperty<Directory>

    /** What the phone itself has. */
    @get:Classpath
    abstract val platform: ConfigurableFileCollection

    @get:OutputFile
    abstract val rules: RegularFileProperty

    /** Libraries name much that is nowhere, for other surroundings than a phone. R8 looks at that by itself. */
    private object Quiet : DiagnosticsHandler {
        override fun modifyDiagnosticsLevel(level: DiagnosticsLevel, diagnostic: Diagnostic): DiagnosticsLevel =
            if (diagnostic is MissingDefinitionsDiagnostic) DiagnosticsLevel.NONE else level
    }

    @TaskAction
    fun trace() {
        val out = rules.get().asFile
        val keep = TraceReferencesKeepRules.builder().setAllowObfuscation(true).setOutputPath(out.toPath()).build()
        val command = TraceReferencesCommand.builder(Quiet)
            .addLibraryFiles(platform.map { it.toPath() })
            .addTargetFiles(classes(appLibraries, appFolders))
            .addSourceFiles(classes(testLibraries, testFolders))
            .setConsumer(keep)
        TraceReferences.run(command.build())
        if ("io.github.obhijatra" !in out.readText()) {
            throw GradleException("OBHIJATRA_KEEP_FOR_TESTS: the tests seem to need nothing of the app.")
        }
        // R8 writes a few methods here anew, and then the tests do not get their new names.
        out.appendText("-keepclassmembernames class kotlin.coroutines.** { *; }\n")
    }

    private fun classes(libraries: ListProperty<RegularFile>, folders: ListProperty<Directory>) =
        libraries.get().map { it.asFile.toPath() } +
            folders.get().flatMap { it.asFileTree }.filter { it.extension == "class" }.map { it.toPath() }
}

androidComponents {
    // Three things about the app that people get differ from the test app: its ID, what stands in its manifest, and
    // that its screens stay out of pictures. The other tests would only say the same again.
    beforeVariants(selector().withBuildType("release")) {
        it.hostTests.getValue(HostTestBuilder.UNIT_TEST_TYPE).enable = true
    }
    onVariants(selector().withBuildType("shrunk")) { variant ->
        // Only there when it is the build that is tried.
        val tests = variant.androidTest ?: return@onVariants
        val keep = tasks.register<KeepForTests>("keepForTests") {
            platform.from(sdkComponents.bootClasspath)
            rules = layout.buildDirectory.file("intermediates/keep_for_tests/rules.pro")
        }
        variant.artifacts.forScope(ScopedArtifacts.Scope.ALL).use(keep)
            .toGet(ScopedArtifact.CLASSES, KeepForTests::appLibraries, KeepForTests::appFolders)
        tests.artifacts.forScope(ScopedArtifacts.Scope.ALL).use(keep)
            .toGet(ScopedArtifact.CLASSES, KeepForTests::testLibraries, KeepForTests::testFolders)
        variant.proguardFiles.add(keep.flatMap { it.rules })
    }

    val texts = rootProject.layout.projectDirectory.file("../THIRD-PARTY-NOTICES.txt")
    // Only what comes from elsewhere, and only what has a file: some names stand for a choice between others.
    val inside = provider { configurations.getByName("releaseRuntimeClasspath") }.flatMap { release ->
        release.incoming.artifactView {
            componentFilter { it is ModuleComponentIdentifier }
        }.artifacts.resolvedArtifacts
    }.map { all -> all.sortedBy { "${it.id.componentIdentifier}" } }
    onVariants { variant ->
        val name = variant.name.replaceFirstChar(Char::uppercase)
        val copy = tasks.register<CopyNotices>("copy${name}Notices") { notices = texts }
        variant.sources.assets?.addGeneratedSourceDirectory(copy, CopyNotices::assets)
        val list = tasks.register<ListLibraries>("list${name}Libraries") {
            licences = layout.projectDirectory.file("licences.txt")
            names = inside.map { all -> all.map { "${it.id.componentIdentifier}" } }
            files = inside.map { all -> all.map { it.file } }
            notices = texts
        }
        variant.sources.assets?.addGeneratedSourceDirectory(list, ListLibraries::assets)
    }
}

if (gateTrap == "pin") {
    configurations.matching { it.name == "gatetrapRuntimeClasspath" }.configureEach {
        resolutionStrategy.eachDependency {
            if ("org.getodk" == requested.group) useVersion(libs.versions.javarosaCollect.get())
        }
    }
}

if (gateTrap == "swap") {
    configurations.matching { it.name == "gatetrapRuntimeClasspath" }.configureEach {
        resolutionStrategy.eachDependency {
            if ("org.getodk" == requested.group) useTarget("joda-time:joda-time:2.10.13")
        }
    }
}

// Robolectric's copy of Android comes through Gradle, so that dependency verification checks it; the tests
// themselves download nothing.
val robolectricSdk: Configuration = configurations.create("robolectricSdk") {
    isCanBeConsumed = false
    isTransitive = false
}

dependencies {
    "robolectricSdk"(libs.robolectric.sdk)
}

val robolectricSdkFolder = tasks.register<Sync>("robolectricSdkFolder") {
    from(robolectricSdk)
    into(layout.buildDirectory.dir("robolectric-sdk"))
}

tasks.withType<Test>().named { it == "testReleaseUnitTest" }.configureEach {
    filter {
        for (test in listOf("ManifestTest", "AppIdentityTest", "HiddenScreensTest")) includeTestsMatching("*.$test")
    }
}

tasks.withType<Test>().configureEach {
    dependsOn(robolectricSdkFolder)
    systemProperty("robolectric.offline", "true")
    systemProperty(
        "robolectric.dependency.dir",
        layout.buildDirectory.dir("robolectric-sdk").get().asFile.absolutePath
    )
    systemProperty("robolectric.graphicsMode", "NATIVE")
    systemProperty("robolectric.pixelCopyRenderMode", "hardware")
    maxHeapSize = "2g"
    // The protocol for EveryErrorHasWordsTest: the repository's own, or that in the folder OBHIJATRA_CONTRACTS names.
    val contracts = providers.environmentVariable("OBHIJATRA_CONTRACTS").orNull
    contracts?.let { systemProperty("OBHIJATRA_CONTRACTS", it) }
    inputs.dir(contracts ?: rootDir.resolveSibling("contracts")).withPathSensitivity(PathSensitivity.RELATIVE)
    // The server program for RealServerPathTest; without it that test is skipped.
    val server = providers.environmentVariable("OBHIJATRA_BIN").orNull
    server?.let {
        systemProperty("OBHIJATRA_BIN", it)
        inputs.file(it).withPathSensitivity(PathSensitivity.NONE)
    }
}
