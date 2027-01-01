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
    // The build's gates (android/build-logic): Google-free, one Bouncy Castle, the engine boundary and the JavaRosa
    // pin, on every classpath of every project and build variant; forbidden calls in the compiled code of every
    // module; the merged manifest of every build variant of the app (CLAUDE.md). They use the Android Gradle Plugin
    // that this file names, so the Android plugins above have to stay.
    id("obhijatra.gates")
}
