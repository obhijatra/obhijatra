// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import java.io.File
import org.gradle.api.Plugin
import org.gradle.api.Project
import org.gradle.testfixtures.ProjectBuilder
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

/** A made-up plugin for the trap test; registered under a banned ID in the test resources only. */
class FakeBannedPlugin : Plugin<Project> {
    override fun apply(target: Project) = Unit
}

/**
 * Seeded traps for the Google-free gate. The made-up libraries live in a temporary folder that
 * each test creates; nothing here is ever part of the app.
 */
class GoogleFreeTest {
    @get:Rule
    val temporary = TemporaryFolder()

    @Test
    fun bannedGroupsAndTheirSubgroupsAreCaught() {
        listOf(
            "com.google.android.gms",
            "com.google.firebase",
            "com.google.mlkit",
            "com.google.android.material",
            "com.google.android.play",
            "com.google.firebase.crashlytics"
        ).forEach { assertTrue(it, GoogleFree.isBanned(it)) }
    }

    @Test
    fun allowedGroupsPass() {
        listOf(
            "androidx.compose.ui",
            "org.jetbrains.kotlin",
            "com.google.guava",
            "com.google.firebaseish",
            "net.zetetic"
        ).forEach { assertTrue(it, !GoogleFree.isBanned(it)) }
    }

    @Test
    fun trapTransitiveFirebaseLibraryFailsTheGate() {
        val repository = temporary.newFolder("repo")
        val firebase = Triple("com.google.firebase", "firebase-common", "1.0")
        val playServices = Triple("com.google.android.gms", "play-services-basement", "1.0")
        pom(repository, "fixture", "innocent-lib", "1.0", dependency = firebase)
        pom(repository, firebase.first, firebase.second, firebase.third, dependency = playServices)
        pom(repository, playServices.first, playServices.second, playServices.third)
        pom(repository, "fixture", "clean-lib", "1.0")

        val project = ProjectBuilder.builder().withProjectDir(temporary.newFolder("project")).build()
        project.repositories.maven { setUrl(repository.toURI()) }
        val configuration = project.configurations.create("releaseRuntimeClasspath")
        project.dependencies.add(configuration.name, "fixture:innocent-lib:1.0")
        project.dependencies.add(configuration.name, "fixture:clean-lib:1.0")

        val ids = GoogleFree.moduleIds(configuration.incoming.resolutionResult.root)
        assertEquals(
            listOf(
                "com.google.android.gms:play-services-basement:1.0",
                "com.google.firebase:firebase-common:1.0",
                "fixture:clean-lib:1.0",
                "fixture:innocent-lib:1.0"
            ),
            ids
        )
        val bad = GoogleFree.violations(ids.map { "releaseRuntimeClasspath $it" })
        assertEquals(
            listOf(
                "releaseRuntimeClasspath com.google.android.gms:play-services-basement:1.0",
                "releaseRuntimeClasspath com.google.firebase:firebase-common:1.0"
            ),
            bad
        )
    }

    @Test
    fun cleanGraphPasses() {
        val entries = listOf(
            "debugRuntimeClasspath androidx.activity:activity-compose:1.13.0",
            "debugRuntimeClasspath junit:junit:4.13.2"
        )
        assertEquals(emptyList<String>(), GoogleFree.violations(entries))
    }

    @Test
    fun trapMissingLibraryStopsTheGate() {
        val repository = temporary.newFolder("empty-repo")
        val project = ProjectBuilder.builder().withProjectDir(temporary.newFolder("project2")).build()
        project.repositories.maven { setUrl(repository.toURI()) }
        val configuration = project.configurations.create("releaseRuntimeClasspath")
        project.dependencies.add(configuration.name, "fixture:missing-lib:1.0")
        try {
            GoogleFree.moduleIds(configuration.incoming.resolutionResult.root)
            fail("The gate must stop when it cannot see the whole graph")
        } catch (expected: org.gradle.api.GradleException) {
            assertTrue(expected.message!!.contains("cannot resolve"))
        }
    }

    @Test
    fun trapBannedGradlePluginStopsTheBuild() {
        val project = ProjectBuilder.builder().withProjectDir(temporary.newFolder("project3")).build()
        project.pluginManager.apply(GatesPlugin::class.java)
        try {
            project.pluginManager.apply("com.google.gms.google-services")
            fail("Applying a banned plugin must fail")
        } catch (expected: Exception) {
            assertTrue(messages(expected), messages(expected).contains("Google-free gate"))
        }
    }

    @Test
    fun pluginRefusesToBeAppliedOutsideTheRoot() {
        val root = ProjectBuilder.builder().withProjectDir(temporary.newFolder("root")).build()
        val child = ProjectBuilder.builder().withName("child").withParent(root).build()
        try {
            child.pluginManager.apply(GatesPlugin::class.java)
            fail("The gate must be applied in the root build file")
        } catch (expected: Exception) {
            assertTrue(messages(expected), messages(expected).contains("root build file"))
        }
    }

    private fun messages(error: Throwable): String =
        generateSequence(error) { it.cause }.mapNotNull { it.message }.joinToString(" | ")

    private fun pom(
        repository: File,
        group: String,
        name: String,
        version: String,
        dependency: Triple<String, String, String>? = null
    ) {
        val folder = File(repository, "${group.replace('.', '/')}/$name/$version").apply { mkdirs() }
        val dependencies = dependency?.let { (g, a, v) ->
            "<dependencies><dependency><groupId>$g</groupId><artifactId>$a</artifactId>" +
                "<version>$v</version></dependency></dependencies>"
        } ?: ""
        val pom = listOf(
            "<?xml version=\"1.0\" encoding=\"UTF-8\"?>",
            "<project xmlns=\"http://maven.apache.org/POM/4.0.0\">",
            "<modelVersion>4.0.0</modelVersion>",
            "<groupId>$group</groupId><artifactId>$name</artifactId><version>$version</version>",
            "<packaging>pom</packaging>",
            dependencies,
            "</project>"
        )
        File(folder, "$name-$version.pom").writeText(pom.joinToString("\n", postfix = "\n"))
    }
}
