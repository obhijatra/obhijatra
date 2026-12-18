plugins {
    alias(libs.plugins.android.application) apply false
    // The Android Gradle Plugin 9 compiles Kotlin itself ("built-in Kotlin"); naming the Kotlin
    // plugin here only pins its version to the catalogue's, so it matches the Compose compiler.
    alias(libs.plugins.kotlin.android) apply false
    alias(libs.plugins.kotlin.compose) apply false
    // Plain Kotlin modules (the form engine in android/engine) and Android's Lint for them.
    alias(libs.plugins.kotlin.jvm) apply false
    alias(libs.plugins.android.lint) apply false
    // The Google-free gate (android/build-logic): fails the build if Google Play services,
    // Firebase, ML Kit or Material Components reach the app, or a banned Gradle plugin is applied.
    id("obhijatra.gates")
}
