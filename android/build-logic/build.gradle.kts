plugins {
    `kotlin-dsl`
}

gradlePlugin {
    plugins {
        register("gates") {
            id = "obhijatra.gates"
            implementationClass = "io.github.obhijatra.buildlogic.GatesPlugin"
        }
    }
}

dependencies {
    // The Android Gradle Plugin's public API: each variant's compiled classes and merged manifest. Compile only:
    // at run time the build's own Android Gradle Plugin supplies these classes, so android/build.gradle.kts must
    // keep declaring it (apply false) beside obhijatra.gates. Not transitive: nothing else is needed to compile,
    // and its Kotlin Gradle Plugin API 2.2.10 would be a new download with no trusted signing key.
    compileOnly(libs.android.gradle.api) { isTransitive = false }
    compileOnly(libs.android.gradle.common.api) { isTransitive = false }
    // Reads compiled classes for the forbidden-API gate (9.9: what the Android Gradle Plugin 9.5.3 uses).
    implementation(libs.asm)
    testImplementation(libs.junit)
}

tasks.test {
    useJUnit()
    // The manifest-rules tests read the committed exported-components list, so a change to that list alone
    // runs them again rather than reusing an earlier result from the build cache.
    inputs.file("../../docs/security/exported-components.md")
        .withPropertyName("exportedComponents")
        .withPathSensitivity(PathSensitivity.RELATIVE)
}
