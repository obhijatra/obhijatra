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
        versionName = "0.0.1-pre-alpha"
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

androidComponents {
    onVariants { variant ->
        val name = variant.name.replaceFirstChar(Char::uppercase)
        val copy = tasks.register<CopyNotices>("copy${name}Notices") {
            notices = rootProject.file("../THIRD-PARTY-NOTICES.txt")
        }
        variant.sources.assets?.addGeneratedSourceDirectory(copy, CopyNotices::assets)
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
}
