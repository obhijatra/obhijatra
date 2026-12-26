import org.gradle.api.tasks.testing.logging.TestExceptionFormat
import org.jetbrains.kotlin.gradle.dsl.JvmTarget

// JavaRosa, ODK's form engine, behind the engine's facade module (Wave 1 step 1). This is the ONLY
// module that may use JavaRosa (tools/ci/check_engine_boundary.py); ENGINE-TOUCHPOINTS.md lists every
// JavaRosa class it uses.
plugins {
    alias(libs.plugins.kotlin.jvm)
    // src/testFixtures: the shared form tests (conformance/), which also run on Android itself.
    `java-test-fixtures`
    // Android's Lint for a plain Kotlin module.
    alias(libs.plugins.android.lint)
}

// JavaRosa 7.0.1 by default; 7.0.0 (the version ODK Collect v2026.4.1 ships) with
// -Pobhijatra.javarosa=7.0.0. Any other value stops the build with a named error that CI's trap expects.
val javaRosaVersion: String = run {
    val allowed = listOf(libs.versions.javarosa.get(), libs.versions.javarosaCollect.get())
    val asked = providers.gradleProperty("obhijatra.javarosa").getOrElse(allowed.first())
    if (asked !in allowed) {
        throw GradleException(
            "OBHIJATRA_JAVAROSA_VERSION_REFUSED: -Pobhijatra.javarosa=$asked is not allowed; " +
                "use ${allowed.joinToString(" or ")}."
        )
    }
    asked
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

// Seeded trap: CI compiles a Java 21-only call with -Pobhijatra.trap.jdk21=engine-javarosa and expects failure.
if (providers.gradleProperty("obhijatra.trap.jdk21").orNull == "engine-javarosa") {
    kotlin.sourceSets.named("main") {
        kotlin.srcDir("src/jdk21Trap/kotlin")
    }
}

lint {
    abortOnError = true
    warningsAsErrors = false
}

dependencies {
    api(project(":engine:api"))
    // JavaRosa is `implementation` only: its types must not reach other modules (the boundary check refuses
    // anything else, and reads comments too).
    implementation("org.getodk:javarosa") {
        version {
            strictly(javaRosaVersion)
        }
    }
    implementation(libs.kotlinx.coroutines.core)

    testImplementation(libs.junit)
}

// Exact library versions are pinned by CI-written lockfiles, one per JavaRosa version:
// gradle.lockfile for 7.0.1 and gradle-javarosa-7.0.0.lockfile for 7.0.0.
dependencyLocking {
    if (javaRosaVersion != libs.versions.javarosa.get()) {
        lockFile.set(layout.projectDirectory.file("gradle-javarosa-$javaRosaVersion.lockfile"))
    }
}
val lockedClasspaths = setOf("compileClasspath", "runtimeClasspath", "testCompileClasspath", "testRuntimeClasspath")
configurations.matching { it.name in lockedClasspaths }.configureEach {
    resolutionStrategy.activateDependencyLocking()
}

tasks.test {
    useJUnit()
    // Each run must really exercise the JavaRosa version asked for, so a result is never reused.
    outputs.upToDateWhen { false }
    outputs.cacheIf { false }
    systemProperty("obhijatra.javarosa.expected", javaRosaVersion)
    // The two downloaded public forms are kept only inside this build folder (never committed).
    systemProperty("obhijatra.testForms.dir", layout.buildDirectory.dir("test-forms").get().asFile.absolutePath)
    // Short evidence notes that CI adds to the job summary.
    systemProperty("obhijatra.reports.dir", layout.buildDirectory.dir("reports/obhijatra").get().asFile.absolutePath)
    // Separate results per JavaRosa version, so CI keeps both.
    reports.junitXml.outputLocation.set(layout.buildDirectory.dir("test-results/javarosa-$javaRosaVersion"))
    reports.html.outputLocation.set(layout.buildDirectory.dir("reports/tests/javarosa-$javaRosaVersion"))
    testLogging {
        events("failed")
        exceptionFormat = TestExceptionFormat.FULL
    }
}
