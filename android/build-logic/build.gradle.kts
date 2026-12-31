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
    // The public interface of the Android Gradle Plugin: the compiled classes and the merged manifest of each build
    // variant. Only to compile against: when the build runs, its own Android Gradle Plugin has these classes, so
    // android/build.gradle.kts has to go on naming that one (apply false) beside obhijatra.gates. Not transitive:
    // nothing else is needed, and its Kotlin Gradle Plugin API 2.2.10 would be a new download that nobody has checked.
    compileOnly(libs.android.gradle.api) { isTransitive = false }
    compileOnly(libs.android.gradle.common.api) { isTransitive = false }
    // Reads compiled classes for the gate against forbidden calls (9.9, as in the Android Gradle Plugin 9.5.3).
    implementation(libs.asm)
    testImplementation(libs.junit)
}

tasks.test {
    useJUnit()
    // Some tests read the reviewed lists of the manifest rules: a change to these alone runs them again.
    inputs.files(fileTree("../../docs/security") { include("*.md") })
        .withPropertyName("reviewedLists")
        .withPathSensitivity(PathSensitivity.RELATIVE)
}
