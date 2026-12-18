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
        // Phones only: 64-bit and 32-bit ARM. (The app has no native code yet; this keeps it so.)
        ndk { abiFilters += listOf("arm64-v8a", "armeabi-v7a") }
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
                // Like step 5's benchmark, gatetrap is not debuggable, so the manifest rules treat it as they treat
                // release; only the "debuggable" trap makes it debuggable, and only the "manifest" trap profileable.
                isDebuggable = gateTrap == "debuggable"
                isProfileable = gateTrap == "manifest"
            }
        }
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

    lint {
        abortOnError = true
        warningsAsErrors = false
        checkDependencies = false
    }
}

dependencies {
    implementation(platform(libs.androidx.compose.bom))
    implementation(libs.androidx.compose.material3)
    implementation(libs.androidx.activity.compose)

    testImplementation(libs.junit)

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
