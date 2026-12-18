// The project's own Gradle plugins (build checks). Built by Gradle before the app.
dependencyResolutionManagement {
    repositoriesMode.set(RepositoriesMode.FAIL_ON_PROJECT_REPOS)
    repositories {
        // Google's Maven repository serves only the Android Gradle Plugin's API here (compile only; see
        // build.gradle.kts), and nothing else may come from it. The main build already verifies these same files
        // with the same signing key (android/gradle/verification-metadata.xml).
        exclusiveContent {
            forRepository { google() }
            filter {
                includeGroup("com.android.tools.build")
            }
        }
        mavenCentral()
        gradlePluginPortal()
    }
    versionCatalogs {
        create("libs") {
            from(files("../gradle/libs.versions.toml"))
        }
    }
}

rootProject.name = "build-logic"
