// Adapted from the owner's earlier obhijatra-survey project (see PROVENANCE.csv).
pluginManagement {
    // The project's own build checks (the supply-chain gates) live in build-logic.
    includeBuild("build-logic")
    repositories {
        google {
            content {
                includeGroupByRegex("androidx(\\..*)?")
                includeGroupByRegex("com\\.android(\\..*)?")
                includeGroupByRegex("com\\.google\\.android(\\..*)?")
                includeGroupByRegex("com\\.google\\.testing\\.platform")
            }
        }
        mavenCentral()
        gradlePluginPortal()
    }
}

dependencyResolutionManagement {
    // Modules may not add their own download sources.
    repositoriesMode.set(RepositoriesMode.FAIL_ON_PROJECT_REPOS)
    repositories {
        // Google's Maven repository serves only Android and AndroidX groups; everything else
        // comes from Maven Central. A library therefore cannot be swapped in from the wrong place.
        exclusiveContent {
            forRepository { google() }
            filter {
                includeGroupByRegex("androidx(\\..*)?")
                includeGroupByRegex("com\\.android(\\..*)?")
                includeGroupByRegex("com\\.google\\.android(\\..*)?")
                includeGroupByRegex("com\\.google\\.testing\\.platform")
            }
        }
        mavenCentral()
    }
}

rootProject.name = "obhijatra"
include(":app")
// The form engine (Wave 1 step 1): engine/api is the facade the app talks to; engine/javarosa is
// the only module that uses JavaRosa. Plain Kotlin modules, so their tests run without Android.
include(":engine:api", ":engine:javarosa")
