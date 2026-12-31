plugins {
    alias(libs.plugins.android.application) apply false
    // The Android Gradle Plugin 9 compiles Kotlin itself ("built-in Kotlin"); naming the Kotlin
    // plugin here only pins its version to the catalogue's, so it matches the Compose compiler.
    alias(libs.plugins.kotlin.android) apply false
    alias(libs.plugins.kotlin.compose) apply false
    alias(libs.plugins.kotlin.serialization) apply false
    alias(libs.plugins.android.library) apply false
    // Plain Kotlin modules (the form engine in android/engine) and Android's Lint for them.
    alias(libs.plugins.kotlin.jvm) apply false
    alias(libs.plugins.android.lint) apply false
    // The build's gates (android/build-logic): Google-free, one Bouncy Castle, the engine boundary and the
    // JavaRosa pin on every classpath; the forbidden-API gate on every module's compiled code; the manifest rules
    // on every app variant (CLAUDE.md). The gates use the Android Gradle Plugin's API from this file's classpath,
    // so the Android plugins above must stay declared here.
    id("obhijatra.gates")
}
