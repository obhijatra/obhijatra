// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
import org.gradle.api.tasks.testing.logging.TestExceptionFormat
import org.jetbrains.kotlin.gradle.dsl.JvmTarget

// Everything that signs, seals or locks, as contracts/crypto-v1.md says: strict JSON, signed messages
// (ES256), sealed packages (age), the PIN (Argon2id) and the boxes in which data lies on the phone. Plain
// Kotlin, tested with the published vectors. Keys that must not leave the phone's key store are only
// interfaces here; sync/android has them.
plugins {
    alias(libs.plugins.kotlin.jvm)
    alias(libs.plugins.kotlin.serialization)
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
    api(libs.kotlinx.serialization.json)
    // Argon2id, through Bouncy Castle's lightweight classes only: its provider is never registered, because
    // Android has an old one of its own under the same name.
    implementation(libs.bouncycastle.prov)
    implementation(libs.kage) {
        // Its published file asks for JUnit's version list, by mistake: test tools do not belong in the app.
        exclude(group = "org.junit", module = "junit-bom")
    }

    testImplementation(libs.junit)
}

tasks.test {
    useJUnit()
    // The published vectors: the repository's own, or those in the folder that OBHIJATRA_CONTRACTS names. Then
    // none may be missing (see Vectors.kt).
    val contracts = providers.environmentVariable("OBHIJATRA_CONTRACTS")
        .orElse(providers.systemProperty("OBHIJATRA_CONTRACTS")).orNull
    contracts?.let { systemProperty("OBHIJATRA_CONTRACTS", it) }
    inputs.dir(contracts ?: rootDir.resolveSibling("contracts")).withPathSensitivity(PathSensitivity.RELATIVE)
    testLogging {
        events("failed")
        exceptionFormat = TestExceptionFormat.FULL
    }
}
