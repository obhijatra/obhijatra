// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
import org.gradle.api.tasks.testing.logging.TestExceptionFormat
import org.jetbrains.kotlin.gradle.dsl.JvmTarget

// The one form in which text is kept, compared and put in order (contracts/xform-profile.md, section 3), for
// every part of the app: the form engine, the store on the phone and the screens. Plain Kotlin without
// libraries.
plugins {
    alias(libs.plugins.kotlin.jvm)
    // Android's Lint for a plain Kotlin module.
    alias(libs.plugins.android.lint)
}

java {
    sourceCompatibility = JavaVersion.VERSION_17
    targetCompatibility = JavaVersion.VERSION_17
}

tasks.withType<JavaCompile>().configureEach {
    options.release.set(17)
}

kotlin {
    compilerOptions {
        jvmTarget.set(JvmTarget.JVM_17)
        // Compile against Java 17's own library, so a call that exists only in newer Java fails here.
        freeCompilerArgs.add("-Xjdk-release=17")
        allWarningsAsErrors.set(true)
    }
}

lint {
    abortOnError = true
    warningsAsErrors = false
}

dependencies {
    testImplementation(libs.junit)
    testImplementation(libs.kotlinx.serialization.json)
}

tasks.test {
    useJUnit()
    // The published vectors: the repository's own, or those in the folder that OBHIJATRA_CONTRACTS names. Then
    // none may be missing.
    val contracts = providers.environmentVariable("OBHIJATRA_CONTRACTS")
        .orElse(providers.systemProperty("OBHIJATRA_CONTRACTS")).orNull
    contracts?.let { systemProperty("OBHIJATRA_CONTRACTS", it) }
    inputs.dir(contracts ?: rootDir.resolveSibling("contracts")).withPathSensitivity(PathSensitivity.RELATIVE)
    testLogging {
        events("failed")
        exceptionFormat = TestExceptionFormat.FULL
    }
}
