plugins {
    alias(libs.plugins.android.application)
    alias(libs.plugins.kotlin.compose)
}

android {
    namespace = "io.github.obhijatra.app"
    // Android 17 SDK, minor release 1 (37.1): Compose 1.13 (BOM 2026.12.00) needs at least 37.1.
    compileSdk {
        version = release(37) {
            minorApiLevel = 1
        }
    }

    defaultConfig {
        applicationId = "io.github.obhijatra.app"
        // Android 10 and newer (ADR-18).
        minSdk = 29
        targetSdk = 37
        versionCode = 1
        versionName = "0.0.1-pre-alpha"
        // Phones only: 64-bit and 32-bit ARM. (The app has no native code yet; this keeps it so.)
        ndk { abiFilters += listOf("arm64-v8a", "armeabi-v7a") }
    }

    buildTypes {
        debug {
            // Test builds install beside a real one and are the only builds sent to Firebase Test Lab.
            applicationIdSuffix = ".debug"
        }
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"))
        }
    }

    buildFeatures {
        compose = true
        // BuildConfig lets the unit test check that test builds never carry the real app ID.
        buildConfig = true
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    lint {
        abortOnError = true
        warningsAsErrors = false
        checkDependencies = false
    }
}

dependencies {
    implementation(platform(libs.androidx.compose.bom))
    implementation(libs.androidx.compose.material3)
    implementation(libs.androidx.activity.compose)

    testImplementation(libs.junit)
}
