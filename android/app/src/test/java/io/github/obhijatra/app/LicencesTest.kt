// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import androidx.test.core.app.ApplicationProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.annotation.Config

@RunWith(AndroidJUnit4::class)
@Config(sdk = [36], application = MadeUpObhijatra::class)
class LicencesTest {
    private val texts = ApplicationProvider.getApplicationContext<MadeUpObhijatra>().licences()
        .map { text -> text.use { it.readText() } }

    @Test
    fun namesEachLibraryInsideTheAppWithItsVersionAndLicence() {
        val list = texts.first().split("$RULE\n")
        assertEquals("Libraries in this app", list[1].trim())
        val groups = list[2].trim().split("\n\n").map { it.lines() }
        for (group in groups) {
            assertTrue("$group", group.size > 2)
            for (library in group.drop(1).dropLast(1)) assertTrue(library, Regex("""\S+ v?\d\S*""").matches(library))
        }
        val named = groups.flatMap { it.drop(1).dropLast(1) }.map { it.substringBefore(' ') }
        // Of each kind one: what the app is written with, what draws it, what reads forms, codes and the store.
        val some = listOf("kotlin-stdlib", "material3-android", "kxml2", "core", "sqlcipher-android", "bcprov-jdk18on")
        assertEquals(emptyList<String>(), some - named.toSet())
        assertEquals(groups.size, groups.distinct().size)
        for (group in groups) assertEquals(group, group.distinct())
        // Nothing that is only there for tests.
        assertEquals(emptyList<String>(), named.filter { "junit" in it || "test" in it })
    }

    @Test
    fun showsTheTextOfTheApacheLicenceOnceAndTheNoticesOfTheWholeProduct() {
        assertEquals(2, texts.first().split("TERMS AND CONDITIONS FOR USE, REPRODUCTION, AND DISTRIBUTION").size)
        assertTrue(RULE in texts.last())
    }

    private companion object {
        val RULE = "=".repeat(80)
    }
}
