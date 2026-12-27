import org.jetbrains.kotlin.gradle.dsl.JvmTarget

// The form-engine facade (Wave 1 step 1): plain Kotlin types the rest of the app uses to fill forms.
// It must never use JavaRosa (tools/ci/check_engine_boundary.py enforces that) and has no library
// dependencies of its own (its CI-written gradle.lockfile shows exactly what it resolves), only :core:text,
// which it hands on to the engine behind it: both must keep text in the same form.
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
    }
}

// Seeded trap: CI compiles a Java 21-only call with -Pobhijatra.trap.jdk21=engine-api and expects failure.
if (providers.gradleProperty("obhijatra.trap.jdk21").orNull == "engine-api") {
    kotlin.sourceSets.named("main") {
        kotlin.srcDir("src/jdk21Trap/kotlin")
    }
}

lint {
    abortOnError = true
    warningsAsErrors = false
}

dependencies {
    api(project(":core:text"))
}

// Exact library versions are pinned in gradle.lockfile (written by CI, never by hand).
val lockedClasspaths = setOf("compileClasspath", "runtimeClasspath", "testCompileClasspath", "testRuntimeClasspath")
configurations.matching { it.name in lockedClasspaths }.configureEach {
    resolutionStrategy.activateDependencyLocking()
}
