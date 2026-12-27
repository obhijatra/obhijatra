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
// Plain Kotlin modules, so that everything that protects or moves data is tested without a phone:
// signing, sealing and the PIN; HTTPS; the store on the phone, sync and corrections. core/text is the one
// form in which all of them, and the form engine, keep and compare text.
include(":core:text", ":core:crypto", ":core:network", ":sync:device")
// Android modules: what the phone itself gives (the database, the key store, the network's state), the
// look, the wording, and the screens.
include(":sync:android", ":capture", ":core:designsystem", ":core:strings")
include(":feature:enrol", ":feature:formentry", ":feature:work")
