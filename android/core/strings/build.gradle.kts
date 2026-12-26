// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// The wording: Android resources made from strings/ by tools/generate.py in this folder, never written by
// hand, and the formatter for their ICU messages (values, plurals, numbers).
plugins {
    alias(libs.plugins.android.library)
    alias(libs.plugins.kotlin.compose)
}

android {
    namespace = "io.github.obhijatra.app.core.strings"
    compileSdk {
        version = release(37) {
            minorApiLevel = 1
        }
    }

    defaultConfig {
        minSdk = 29
    }

    buildFeatures {
        compose = true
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
    }
}

dependencies {
    implementation(platform(libs.androidx.compose.bom))
    api(libs.androidx.compose.foundation)

    testImplementation(libs.junit)
    testImplementation(libs.robolectric)
    testImplementation(libs.androidx.test.ext.junit)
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
