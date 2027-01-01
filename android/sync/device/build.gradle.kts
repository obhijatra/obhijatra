// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
import org.gradle.api.tasks.testing.logging.TestExceptionFormat
import org.jetbrains.kotlin.gradle.dsl.JvmTarget

// One person's data on this phone and its way to and from the server (contracts/osp-v1.md and
// stability-v1.md): joining, the locked store, pulling forms and lists, packing and sending records,
// corrections, commands of the administrator. Plain Kotlin behind small interfaces for the database, the
// key store, the network and the clock, so that all of it is tested without a phone.
plugins {
    alias(libs.plugins.kotlin.jvm)
    alias(libs.plugins.kotlin.serialization)
    // src/testFixtures: a database, keys, a clock and a server for tests, also those of other modules.
    `java-test-fixtures`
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
    api(project(":core:crypto"))
    implementation(project(":core:text"))
    api(libs.kotlinx.coroutines.core)
    implementation(libs.kotlinx.serialization.json)

    testImplementation(libs.junit)
    testImplementation(libs.kotlinx.coroutines.test)
    // DatabaseContract is a test class that other modules run on their own database.
    testFixturesApi(libs.junit)
    testFixturesApi(libs.kotlinx.coroutines.test)
    testFixturesImplementation(libs.sqlite.jdbc)
    // The other end of sealing: a made-up office opens what the phone has sealed. The app itself never does.
    testFixturesImplementation(libs.kage) {
        exclude(group = "org.junit", module = "junit-bom")
    }
    testImplementation(project(":core:network"))
    // Certificates of strangers, and somebody who shows them.
    testImplementation(testFixtures(project(":core:network")))
}

tasks.test {
    useJUnit()
    // About what an app gets on a phone with 2 GB. Whatever holds a video in memory as a whole fails here.
    maxHeapSize = "192m"
    // The published vectors: the repository's own, or those in the folder that OBHIJATRA_CONTRACTS names. Then
    // none may be missing (see Vectors.kt).
    val contracts = providers.environmentVariable("OBHIJATRA_CONTRACTS")
        .orElse(providers.systemProperty("OBHIJATRA_CONTRACTS")).orNull
    contracts?.let { systemProperty("OBHIJATRA_CONTRACTS", it) }
    inputs.dir(contracts ?: rootDir.resolveSibling("contracts")).withPathSensitivity(PathSensitivity.RELATIVE)
    // The server program for RealServerTest; without it that test is skipped.
    val server = providers.environmentVariable("OBHIJATRA_BIN")
        .orElse(providers.systemProperty("OBHIJATRA_BIN")).orNull
    server?.let {
        systemProperty("OBHIJATRA_BIN", it)
        inputs.file(it).withPathSensitivity(PathSensitivity.NONE)
    }
    testLogging {
        events("failed")
        exceptionFormat = TestExceptionFormat.FULL
    }
}
