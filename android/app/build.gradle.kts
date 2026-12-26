import java.util.zip.ZipFile
import org.gradle.api.artifacts.component.ModuleComponentIdentifier

plugins {
    alias(libs.plugins.android.application)
    alias(libs.plugins.kotlin.compose)
}

// Seeded traps for the supply-chain gates (android/build-logic; Wave 1 step 2). Only CI sets
// -Pobhijatra.trap.variant (tools/ci/gate_traps.sh); it adds a made-up build type, `gatetrap`, that normal
// builds never have, so CI can prove the gates cover a build type they have never seen, and catch what each
// mode adds. A trap can only add to a build; nothing here switches a gate off.
val gateTrapModes = listOf("plain", "boundary", "pin", "swap", "bouncyCastle", "desugar")
val gateTrap: String? = providers.gradleProperty("obhijatra.trap.variant").orNull
if (gateTrap != null && gateTrap !in gateTrapModes) {
    throw GradleException(
        "OBHIJATRA_TRAP_REFUSED: -Pobhijatra.trap.variant=$gateTrap is not one of ${gateTrapModes.joinToString()}."
    )
}

val emulator = providers.gradleProperty("obhijatra.emulator").orNull == "true"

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
        }
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"))
        }
        if (gateTrap != null) {
            create("gatetrap") {
                initWith(getByName("debug"))
                applicationIdSuffix = ".gatetrap"
                // Library modules have no gatetrap build type; use their debug one.
                matchingFallbacks += "debug"
            }
        }
    }

    androidResources {
        // Libraries bring their few words in some eighty languages.
        localeFilters += listOf("en", "bn")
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

androidComponents {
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
