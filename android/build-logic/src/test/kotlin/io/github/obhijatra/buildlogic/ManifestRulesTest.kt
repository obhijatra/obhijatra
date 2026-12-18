// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * Seeded traps for the manifest rules (Wave 1 step 2c; IC-117, IC-114, SE-02) and the exported-components list.
 * Every manifest here is a made-up merged AndroidManifest.xml written as text; the rows come from a small fixture
 * list shaped like docs/security/exported-components.md, except in committedListParses, which reads the real one.
 */
class ManifestRulesTest {
    private val starting = ExportedList.parse(listText(STARTING_ROWS))

    @Test
    fun launcherAndProfileReceiverPass() {
        val debug = rules(manifest(application = DEBUGGABLE), variant("debug"))
        assertEquals(emptyList<String>(), debug.problems)
        assertEquals(
            listOf(
                found(
                    component = MAIN_ACTIVITY,
                    actions = "android.intent.action.MAIN",
                    categories = "android.intent.category.LAUNCHER"
                )
            ) + PROFILE_ACTIONS.sorted().map {
                found(kind = "receiver", component = PROFILE_RECEIVER, permissions = DUMP, actions = it)
            },
            debug.rowsFound
        )
        val release = rules(manifest(), variant("release"))
        assertEquals(emptyList<String>(), release.problems)
        assertEquals(5, release.rowsFound.size)
        assertTrue(release.rowsFound.all { it.startsWith("| android/app | release | ") && it.endsWith(" | ? |") })
    }

    @Test
    fun trapUnlistedExportedActivity() {
        val extra = """<activity android:name="$NS.Extra" android:exported="true" """ + AFFINITY
        val result = rules(manifest(TODAY + extra))
        assertEquals(listOf(unlisted(found(component = "$NS.Extra"))), result.problems)
    }

    @Test
    fun trapViewActionCategoryOrDataAddedToTheLauncher() {
        val listedLauncher = listedButMissing(
            "activity $MAIN_ACTIVITY (line 6: permissions -; actions android.intent.action.MAIN; " +
                "categories android.intent.category.LAUNCHER; data -)"
        )
        val view = rules(manifest(launcher("""<action android:name="android.intent.action.VIEW" />""") + RECEIVER))
        assertEquals(
            listOf(
                unlisted(
                    found(
                        component = MAIN_ACTIVITY,
                        actions = "android.intent.action.MAIN, android.intent.action.VIEW",
                        categories = "android.intent.category.LAUNCHER"
                    )
                ),
                listedLauncher
            ),
            view.problems
        )
        val browsable = rules(
            manifest(launcher("""<category android:name="android.intent.category.BROWSABLE" />""") + RECEIVER)
        )
        assertEquals(
            listOf(
                unlisted(
                    found(
                        component = MAIN_ACTIVITY,
                        actions = "android.intent.action.MAIN",
                        categories = "android.intent.category.BROWSABLE, android.intent.category.LAUNCHER"
                    )
                ),
                listedLauncher
            ),
            browsable.problems
        )
        val data = rules(
            manifest(
                launcher("""<data android:scheme="content" android:mimeType="application/zip" />""") + RECEIVER
            )
        )
        assertEquals(
            listOf(
                unlisted(
                    found(
                        component = MAIN_ACTIVITY,
                        actions = "android.intent.action.MAIN",
                        categories = "android.intent.category.LAUNCHER",
                        data = "mimeType=application/zip scheme=content"
                    )
                ),
                listedLauncher
            ),
            data.problems
        )
    }

    @Test
    fun trapExportedByIntentFilterWithoutTheAttribute() {
        val service = """<service android:name=".SyncService"><intent-filter>""" +
            """<action android:name="$NS.SYNC" /></intent-filter></service>"""
        val result = rules(manifest(TODAY + service))
        assertEquals(
            listOf(unlisted(found(kind = "service", component = "$NS.SyncService", actions = "$NS.SYNC"))),
            result.problems
        )
    }

    @Test
    fun providerWithoutExportedAndNoFilterIsNotExported() {
        val quiet = """<provider android:name=".Files" android:authorities="$NS.files" />""" +
            """<provider android:name=".Filtered" android:authorities="$NS.filtered"><intent-filter>""" +
            """<action android:name="android.content.action.DOCUMENTS_PROVIDER" /></intent-filter></provider>""" +
            """<receiver android:name=".Quiet" />""" +
            """<service android:name=".Closed" android:exported="false"><intent-filter>""" +
            """<action android:name="$NS.CLOSED" /></intent-filter></service>"""
        assertEquals(emptyList<String>(), rules(manifest(TODAY + quiet)).problems)

        // A provider that says it is exported is exported.
        val open = """<provider android:name=".Open" android:authorities="$NS.open" android:exported="true" />"""
        assertEquals(
            listOf(unlisted(found(kind = "provider", component = "$NS.Open"))),
            rules(manifest(TODAY + open)).problems
        )
    }

    @Test
    fun trapNonLiteralExported() {
        // aapt2 reads "True" and " true" as true; only the exact words true and false are accepted.
        for (value in listOf("True", "TRUE", " true", "1", "@bool/exported", "")) {
            val odd = """<activity android:name=".Odd" android:exported="$value" android:taskAffinity="">""" +
                """<intent-filter><action android:name="$NS.ODD" /></intent-filter></activity>"""
            assertEquals(
                value,
                listOf(
                    "android/app debug: activity $NS.Odd has android:exported=\"$value\", which is not exactly " +
                        "true or false"
                ),
                rules(manifest(TODAY + odd)).problems
            )
        }
    }

    @Test
    fun trapMissingOrNonEmptyTaskAffinity() {
        val missing = """<activity android:name=".NoAffinity" android:exported="false" />"""
        assertFalse("the missing case must really miss the attribute", "taskAffinity" in missing)
        assertEquals(listOf(noAffinity("$NS.NoAffinity")), rules(manifest(TODAY + missing)).problems)

        val own = """<activity android:name=".OwnAffinity" android:exported="false" """ +
            """android:taskAffinity="$NS.other" />"""
        assertEquals(listOf(noAffinity("$NS.OwnAffinity")), rules(manifest(TODAY + own)).problems)

        // An attribute outside the android namespace is not android:taskAffinity.
        val plain = """<activity android:name=".PlainAttribute" android:exported="false" taskAffinity="" />"""
        assertEquals(listOf(noAffinity("$NS.PlainAttribute")), rules(manifest(TODAY + plain)).problems)

        // An activity-alias opens its target activity's task, so it needs no taskAffinity of its own.
        val alias = """<activity-alias android:name=".Alias" android:targetActivity="$MAIN_ACTIVITY" """ +
            """android:exported="false" />"""
        assertEquals(emptyList<String>(), rules(manifest(TODAY + alias)).problems)
    }

    @Test
    fun trapDebuggableOutsideDebug() {
        val releaseSuffix = "android/app release is debuggable but its application ID $NS has no test suffix " +
            "(.debug, .testlab) (SE-02)"
        // By the merged manifest alone.
        assertEquals(
            listOf(
                "android/app release is debuggable (build type setting: false; merged manifest: true); only debug " +
                    "may be (SE-02)",
                releaseSuffix
            ),
            rules(manifest(application = DEBUGGABLE), variant("release")).problems
        )
        // By the build type alone.
        assertEquals(
            listOf(
                "android/app release is debuggable (build type setting: true; merged manifest: absent); only debug " +
                    "may be (SE-02)",
                releaseSuffix
            ),
            rules(manifest(), variant("release", debuggable = true)).problems
        )
        // aapt2 reads these as true too, so only an exact "false" is off.
        for (value in listOf(" TRUE ", "True", "@bool/x", "1")) {
            val problems = rules(
                manifest(application = """android:debuggable="$value""""),
                variant("release")
            ).problems
            assertEquals(
                value,
                listOf(
                    "android/app release is debuggable (build type setting: false; merged manifest: $value); only " +
                        "debug may be (SE-02)",
                    releaseSuffix
                ),
                problems
            )
        }
        assertEquals(
            emptyList<String>(),
            rules(manifest(application = """android:debuggable="false""""), variant("release")).problems
        )
        // The CI debuggable trap: gatetrap's build type is debuggable, and the merger writes it into the manifest.
        assertEquals(
            listOf(
                "android/app gatetrap is debuggable (build type setting: true; merged manifest: true); only debug " +
                    "may be (SE-02)",
                "android/app gatetrap is debuggable but its application ID $NS.gatetrap has no test suffix " +
                    "(.debug, .testlab) (SE-02)"
            ),
            rules(manifest(application = DEBUGGABLE), variant("gatetrap", debuggable = true)).problems
        )
    }

    @Test
    fun debugMayBeDebuggable() {
        assertEquals(emptyList<String>(), rules(manifest(application = DEBUGGABLE), variant("debug")).problems)
        assertEquals(
            emptyList<String>(),
            rules(manifest(application = DEBUGGABLE), variant("debug", applicationId = "$NS.testlab")).problems
        )
    }

    @Test
    fun trapDebuggableWithoutTestSuffix() {
        for (id in listOf(NS, "${NS}debug", "$NS.debug.extra")) {
            assertEquals(
                id,
                listOf(
                    "android/app debug is debuggable but its application ID $id has no test suffix " +
                        "(.debug, .testlab) (SE-02)"
                ),
                rules(manifest(application = DEBUGGABLE), variant("debug", applicationId = id)).problems
            )
        }
    }

    @Test
    fun trapProfileableInRelease() {
        val expected = listOf(
            "android/app release has a <profileable> element; only benchmark may (SE-02)",
            "android/app release has a <profileable> element but its application ID $NS has no .benchmark suffix " +
                "(SE-02)"
        )
        // Any element of that name counts, whatever its attributes and wherever it stands.
        for (profileable in listOf(
            """<profileable android:shell="true" />""",
            """<profileable android:shell="false" android:enabled="false" />"""
        )) {
            assertEquals(profileable, expected, rules(manifest(TODAY + profileable), variant("release")).problems)
        }
        assertEquals(expected, rules(manifest(outside = "<profileable />"), variant("release")).problems)
    }

    @Test
    fun benchmarkMayBeProfileable() {
        val profileable = TODAY + """<profileable android:shell="true" />"""
        assertEquals(emptyList<String>(), rules(manifest(profileable), variant("benchmark")).problems)
        assertEquals(
            listOf(
                "android/app benchmark has a <profileable> element but its application ID $NS has no .benchmark " +
                    "suffix (SE-02)"
            ),
            rules(manifest(profileable), variant("benchmark", applicationId = NS)).problems
        )
    }

    @Test
    fun trapAaptDebugModeOutsideDebug() {
        val aapt = listOf("--no-version-vectors", "--debug-mode")
        assertEquals(
            listOf(
                "android/app release passes aapt2 --debug-mode; only debug may be debuggable (SE-02)",
                "android/app release is debuggable but its application ID $NS has no test suffix " +
                    "(.debug, .testlab) (SE-02)"
            ),
            rules(manifest(), variant("release", aaptParameters = aapt)).problems
        )
        assertEquals(
            emptyList<String>(),
            rules(manifest(application = DEBUGGABLE), variant("debug", aaptParameters = aapt)).problems
        )
        // --debug-mode alone makes a debug build debuggable, so it still needs a test suffix.
        assertEquals(
            listOf(
                "android/app debug is debuggable but its application ID $NS has no test suffix " +
                    "(.debug, .testlab) (SE-02)"
            ),
            rules(
                manifest(),
                variant("debug", applicationId = NS, debuggable = false, aaptParameters = aapt)
            ).problems
        )
    }

    @Test
    fun trapLargeHeapInAnyForm() {
        for (value in listOf("false", "true", "")) {
            assertEquals(
                value,
                listOf("android/app release sets android:largeHeap (ADR-18 D20; IC-96)"),
                rules(manifest(application = """android:largeHeap="$value""""), variant("release")).problems
            )
        }
    }

    @Test
    fun trapInternetPermission() {
        val expected = listOf(
            "android/app release requests android.permission.INTERNET; only a module named in " +
                "ManifestRules.INTERNET_MODULES may (IC-114)"
        )
        for (element in listOf("uses-permission", "uses-permission-sdk-23", "uses-permission-sdk-m")) {
            val request = """<$element android:name="android.permission.INTERNET" />"""
            assertEquals(element, expected, rules(manifest(outside = request), variant("release")).problems)
        }
        val other = """<uses-permission android:name="android.permission.ACCESS_NETWORK_STATE" />"""
        assertEquals(emptyList<String>(), rules(manifest(outside = other), variant("release")).problems)
    }

    @Test
    fun trapListedComponentMissing() {
        val missing = PROFILE_ACTIONS.mapIndexed { index, action ->
            listedButMissing(
                "receiver $PROFILE_RECEIVER (line ${7 + index}: permissions $DUMP; actions $action; categories -; " +
                    "data -)"
            )
        }
        assertEquals(missing, rules(manifest(launcher())).problems)

        val notExported = """<receiver android:name="$PROFILE_RECEIVER" android:exported="false" """ +
            """android:permission="android.permission.DUMP" />"""
        assertEquals(missing, rules(manifest(launcher() + notExported)).problems)

        // The permission is part of the row: without it, every row is both unlisted and missing.
        val withoutPermission = rules(manifest(launcher() + RECEIVER.replace(" android:permission=\"$DUMP_NAME\"", "")))
        assertEquals(8, withoutPermission.problems.size)
        assertTrue(missing.all { it in withoutPermission.problems })
    }

    @Test
    fun rowForAnotherBuildTypeDoesNotApply() {
        val list = ExportedList.parse(
            listText(
                STARTING_ROWS +
                    row(buildTypes = "release", component = "$NS.ReleaseOnly") +
                    row(buildTypes = "debug, benchmark", component = "$NS.DebugAndBenchmark")
            )
        )
        val releaseOnly = """<activity android:name=".ReleaseOnly" android:exported="true" """ + AFFINITY
        val debugAndBenchmark = """<activity android:name=".DebugAndBenchmark" android:exported="true" """ + AFFINITY
        assertEquals(
            listOf(unlisted(found(component = "$NS.ReleaseOnly"))),
            rules(manifest(TODAY + releaseOnly + debugAndBenchmark), variant("debug"), list).problems
        )
        assertEquals(
            emptyList<String>(),
            rules(manifest(TODAY + releaseOnly), variant("release"), list).problems
        )
        assertEquals(
            emptyList<String>(),
            rules(manifest(TODAY + debugAndBenchmark), variant("benchmark"), list).problems
        )
        assertEquals(
            listOf(
                listedButMissing(
                    "activity $NS.ReleaseOnly (line 11: permissions -; actions -; categories -; data -)",
                    buildType = "release"
                )
            ),
            rules(manifest(), variant("release"), list).problems
        )
        assertEquals(
            listOf("$NS.DebugAndBenchmark"),
            list.rowsFor("android/app", "benchmark").map { it.component }.filter { "Debug" in it }
        )
    }

    @Test
    fun rowsOfAnotherModuleNeverApply() {
        val list = ExportedList.parse(listText(STARTING_ROWS + row(module = SPIKE, component = "$NS.SpikeOnly")))
        val spikeOnly = """<activity android:name=".SpikeOnly" android:exported="true" """ + AFFINITY
        assertEquals(
            listOf(unlisted(found(component = "$NS.SpikeOnly"))),
            rules(manifest(TODAY + spikeOnly), variant("debug"), list).problems
        )
        assertEquals(
            emptyList<String>(),
            rules(manifest(spikeOnly), variant("debug", module = SPIKE), list).problems
        )
        assertEquals(listOf("$NS.SpikeOnly"), list.rowsFor(SPIKE, "debug").map { it.component })
        // android/app's rows never cover the spike's own :app.
        val spikeWithToday = rules(manifest(TODAY + spikeOnly), variant("debug", module = SPIKE), list)
        assertEquals(5, spikeWithToday.problems.size)
        assertTrue(spikeWithToday.problems.all { it.startsWith("$SPIKE debug: ") && "is exported but not" in it })
    }

    @Test
    fun relativeNamesUseTheNamespace() {
        val list = ExportedList.parse(
            listText(
                STARTING_ROWS +
                    row(component = "$NS.Dotted") +
                    row(component = "$NS.Bare") +
                    row(kind = "receiver", component = "other.pkg.Full")
            )
        )
        val components = """<activity android:name=".Dotted" android:exported="true" """ + AFFINITY +
            """<activity android:name="Bare" android:exported="true" """ + AFFINITY +
            """<receiver android:name="other.pkg.Full" android:exported="true" />"""
        assertEquals(emptyList<String>(), rules(manifest(TODAY + components), variant("debug"), list).problems)
    }

    @Test
    fun doctypeIsRefused() {
        val prefix = "android/app debug: cannot read the merged manifest: "
        val doctype = "<?xml version=\"1.0\"?>\n" +
            "<!DOCTYPE manifest [<!ENTITY secret SYSTEM \"file:///etc/hostname\">]>\n" +
            "<manifest xmlns:android=\"$ANDROID\"><application android:label=\"&secret;\" /></manifest>"
        for (text in listOf(doctype, "<manifest>", "not xml at all", "")) {
            val result = rules(text)
            assertEquals(text, 1, result.problems.size)
            assertTrue(result.problems.single(), result.problems.single().startsWith(prefix))
            assertEquals(emptyList<String>(), result.rowsFound)
        }
        assertEquals(
            listOf(prefix + "its root element is <application>, not <manifest>"),
            rules("<application xmlns:android=\"$ANDROID\" />").problems
        )
        assertEquals(
            listOf(prefix + "its root element is <x:manifest>, not <manifest>"),
            rules("<x:manifest xmlns:x=\"urn:made-up\" />").problems
        )
    }

    @Test
    fun trapComponentInAnotherNamespace() {
        // aapt2 keeps a made-up namespace, and Android may read the element by its local name (critique 0.12).
        val hidden = """<x:activity xmlns:x="urn:made-up" android:name=".Hidden" android:exported="true" />"""
        assertEquals(
            listOf(
                "android/app debug: element urn:made-up:activity is in a namespace the rules do not read",
                unlisted(found(component = "$NS.Hidden")),
                noAffinity("$NS.Hidden")
            ),
            rules(manifest(TODAY + hidden)).problems
        )
        val androidNamespace = """<android:activity android:name=".InAndroid" android:exported="false" """ +
            """android:taskAffinity="" />"""
        assertEquals(
            listOf("android/app debug: element $ANDROID:activity is in a namespace the rules do not read"),
            rules(manifest(TODAY + androidNamespace)).problems
        )
        val sneakyFilter = """<activity android:name=".Sneaky" android:taskAffinity="">""" +
            """<x:intent-filter xmlns:x="urn:made-up"><action android:name="android.intent.action.VIEW" />""" +
            """</x:intent-filter></activity>"""
        assertEquals(
            listOf(
                "android/app debug: element urn:made-up:intent-filter is in a namespace the rules do not read",
                unlisted(found(component = "$NS.Sneaky", actions = "android.intent.action.VIEW"))
            ),
            rules(manifest(TODAY + sneakyFilter)).problems
        )
    }

    @Test
    fun manifestTrapShapeGivesExactlyItsEightProblems() {
        // The CI manifest trap (tools/ci/gate_traps.sh): gatetrap is not debuggable by its build type, is
        // profileable, and its overlay adds debuggable, largeHeap, INTERNET and two activities.
        val overlay = TODAY +
            """<activity android:name="$NS.GateTrapExportedActivity" android:exported="true" """ + AFFINITY +
            """<activity android:name="$NS.GateTrapAffinityActivity" android:exported="false" />""" +
            """<profileable android:shell="true" />"""
        val result = rules(
            manifest(
                overlay,
                application = """android:debuggable="true" android:largeHeap="false"""",
                outside = """<uses-permission android:name="android.permission.INTERNET" />"""
            ),
            variant("gatetrap", debuggable = false)
        )
        val expected = listOf(
            "activity io.github.obhijatra.app.GateTrapExportedActivity is exported but not listed",
            "activity io.github.obhijatra.app.GateTrapAffinityActivity does not set android:taskAffinity=\"\"",
            "android/app gatetrap is debuggable (build type setting: false; merged manifest: true)",
            "android/app gatetrap is debuggable but its application ID io.github.obhijatra.app.gatetrap has no " +
                "test suffix",
            "android/app gatetrap has a <profileable> element; only benchmark may",
            "android/app gatetrap has a <profileable> element but its application ID " +
                "io.github.obhijatra.app.gatetrap has no .benchmark suffix",
            "android/app gatetrap sets android:largeHeap",
            "android/app gatetrap requests android.permission.INTERNET"
        )
        assertEquals(result.problems.joinToString("\n"), 8, result.problems.size)
        for (text in expected) {
            assertEquals(text, 1, result.problems.count { text in it })
        }
    }

    @Test
    fun listErrors() {
        assertListError(3, "# Nothing here\n\nJust prose.\n")
        assertListError(3, listOf("# Two begins", BEGIN, BEGIN, HEADER, SEPARATOR, END).joinToString("\n"))
        assertListError(2, listOf("# End first", END, BEGIN, HEADER, SEPARATOR).joinToString("\n"))
        assertListError(5, listOf("# No end", "", BEGIN, HEADER, SEPARATOR).joinToString("\n"))
        val wrongHeader = "| Module | Build types | Kind | Component | Permissions | Actions | Categories | Data |"
        assertListError(4, listOf("# Wrong header", "", BEGIN, wrongHeader, SEPARATOR, END).joinToString("\n"))
        assertListError(5, listOf("# No separator", "", BEGIN, HEADER, row(), END).joinToString("\n"))
        assertListError(6, listText(listOf("| android/app | all | activity | $NS.Extra | - | - | - | A test row. |")))
        assertListError(6, listText(listOf(row(kind = "fragment"))))
        assertListError(6, listText(listOf(row(buildTypes = "Debug"))))
        assertListError(6, listText(listOf(row(buildTypes = "all, debug"))))
        assertListError(6, listText(listOf(row(buildTypes = "debug, debug"))))
        assertListError(6, listText(listOf(row(module = "android/app/"))))
        assertListError(6, listText(listOf(row(component = "NoDot"))))
        assertListError(6, listText(listOf(row(component = "$NS.With Space"))))
        assertListError(6, listText(listOf(row(permissions = "perm=android.permission.DUMP"))))
        assertListError(6, listText(listOf(row(permissions = "writePermission=a.B permission=a.C"))))
        assertListError(6, listText(listOf(row(permissions = "permission=a.B permission=a.C"))))
        assertListError(6, listText(listOf(row(actions = "a.B,,a.C"))))
        assertListError(6, listText(listOf(row(actions = "a.B, a.B"))))
        assertListError(6, listText(listOf(row(data = "scheme=content;; host=x"))))
        assertListError(6, listText(listOf(row(data = "scheme=content scheme=file"))))
        assertListError(6, listText(listOf(row(data = "pathPattern=%G1"))))
        assertListError(6, listText(listOf(row(data = "noEquals"))))
        assertListError(6, listText(listOf(row(why = "?"))))
        assertListError(6, listText(listOf(row(why = "Hidden <!-- text"))))
        assertListError(6, listText(listOf(row(why = "Escaped \\| border"))))
        assertListError(6, listText(listOf("Prose between the markers.")))
        assertListError(6, listText(listOf("")))
        // The same key with overlapping build types, also behind an earlier row that does not overlap.
        assertListError(7, listText(listOf(row(), row(buildTypes = "debug"))))
        assertListError(8, listText(listOf(row(buildTypes = "release"), row(buildTypes = "debug"), row())))
        val behind = listOf("release", "debug", "benchmark, debug").map { row(buildTypes = it) }
        assertListError(8, listText(behind))

        // These are not errors: other build types, other modules, or another filter.
        val fine = ExportedList.parse(
            listText(
                listOf(
                    row(buildTypes = "release"),
                    row(buildTypes = "debug, benchmark"),
                    row(module = SPIKE),
                    row(actions = "$NS.OTHER")
                )
            )
        )
        assertEquals(4, fine.rows.size)
    }

    @Test
    fun dataIsEncodedAndCompared() {
        val open = """<activity android:name=".Open" android:exported="true" android:taskAffinity="">""" +
            """<intent-filter><action android:name="android.intent.action.VIEW" />""" +
            """<data android:scheme="content" android:pathPattern="a|b c" />""" +
            """<data android:mimeType="application/zip" /><data android:host="ডেটা.example" />""" +
            """</intent-filter></activity>"""
        val encoded = "host=%E0%A6%A1%E0%A7%87%E0%A6%9F%E0%A6%BE.example; mimeType=application/zip; " +
            "pathPattern=a%7Cb%20c scheme=content"
        // The list may write attributes, elements and hex digits in any order or case.
        val written = "scheme=content pathPattern=a%7cb%20c; mimeType=application/zip; " +
            "host=%e0%a6%a1%e0%a7%87%e0%a6%9f%e0%a6%be.example"
        val list = ExportedList.parse(
            listText(
                STARTING_ROWS +
                    row(component = "$NS.Open", actions = "android.intent.action.VIEW", data = written)
            )
        )
        val result = rules(manifest(TODAY + open), variant("debug"), list)
        assertEquals(emptyList<String>(), result.problems)
        val foundRow = found(component = "$NS.Open", actions = "android.intent.action.VIEW", data = encoded)
        assertTrue(result.rowsFound.joinToString("\n"), foundRow in result.rowsFound)

        // A found row, with a reason added, reads back as the same row.
        val pasted = ExportedList.parse(listText(listOf(foundRow.replace("| ? |", "| Round trip. |"))))
        assertEquals(list.rows.last().key(), pasted.rows.single().key())
        assertEquals(listOf("pathPattern=a%7Cb%20c scheme=content"), pasted.rows.single().data.filter { "a%7C" in it })

        // One more space in the value is another row.
        val changed = rules(manifest(TODAY + open.replace("a|b c", "a|b  c")), variant("debug"), list)
        assertEquals(2, changed.problems.size)
    }

    @Test
    fun committedListParses() {
        // Gradle runs the tests in android/build-logic, so the list is two folders up.
        val file = File("../../docs/security/exported-components.md")
        assertTrue("not found: ${file.absolutePath}", file.isFile)
        val list = ExportedList.parse(file.readText())
        assertEquals(5, list.rows.size)
        val launcher = list.rows.first()
        assertEquals("android/app", launcher.module)
        assertNull(launcher.buildTypes)
        assertEquals("activity", launcher.kind)
        assertEquals(MAIN_ACTIVITY, launcher.component)
        assertEquals("-", launcher.permissions)
        assertEquals(listOf("android.intent.action.MAIN"), launcher.actions)
        assertEquals(listOf("android.intent.category.LAUNCHER"), launcher.categories)
        assertEquals(emptyList<String>(), launcher.data)
        // Today's manifest shape passes against the committed list in debug and release.
        assertEquals(emptyList<String>(), rules(manifest(application = DEBUGGABLE), variant("debug"), list).problems)
        assertEquals(emptyList<String>(), rules(manifest(), variant("release"), list).problems)
    }

    private fun rules(
        manifest: String,
        build: ManifestRules.Variant = variant("debug"),
        list: ExportedList = starting
    ): ManifestRules.Result = ManifestRules.check(manifest, list, build)

    private fun assertListError(line: Int, text: String) {
        val error = assertThrows(IllegalArgumentException::class.java) { ExportedList.parse(text) }
        val message = error.message.orEmpty()
        assertTrue(message, message.startsWith("line $line: "))
    }

    private companion object {
        const val NS = "io.github.obhijatra.app"
        const val ANDROID = ManifestRules.ANDROID_NS
        const val SPIKE = "spikes/s-18-1/app"
        const val MAIN_ACTIVITY = "$NS.MainActivity"
        const val PROFILE_RECEIVER = "androidx.profileinstaller.ProfileInstallReceiver"
        const val DUMP_NAME = "android.permission.DUMP"
        const val DUMP = "permission=$DUMP_NAME"
        const val DEBUGGABLE = """android:debuggable="true""""
        const val AFFINITY = """android:taskAffinity="" />"""
        const val BEGIN = "<!-- exported-components:begin -->"
        const val END = "<!-- exported-components:end -->"
        const val HEADER =
            "| Module | Build types | Kind | Component | Permissions | Actions | Categories | Data | Why |"
        const val SEPARATOR = "|---|---|---|---|---|---|---|---|---|"

        /** Listed in this order in the starting rows (lines 7 to 10 of the fixture list). */
        val PROFILE_ACTIONS = listOf("BENCHMARK_OPERATION", "INSTALL_PROFILE", "SAVE_PROFILE", "SKIP_FILE")
            .map { "androidx.profileinstaller.action.$it" }

        val STARTING_ROWS = listOf(
            row(
                component = MAIN_ACTIVITY,
                actions = "android.intent.action.MAIN",
                categories = "android.intent.category.LAUNCHER",
                why = "The launcher."
            )
        ) + PROFILE_ACTIONS.map {
            row(kind = "receiver", component = PROFILE_RECEIVER, permissions = DUMP, actions = it, why = "Profiles.")
        }

        /** The receiver as AndroidX Profile Installer's manifest declares it, with its four filters. */
        val RECEIVER = """<receiver android:name="$PROFILE_RECEIVER" android:directBootAware="false" """ +
            """android:enabled="true" android:exported="true" android:permission="$DUMP_NAME">""" +
            PROFILE_ACTIONS.joinToString("") {
                """<intent-filter><action android:name="$it" /></intent-filter>"""
            } +
            "</receiver>"

        /** Today's merged manifest's components: the launcher, Profile Installer's receiver and AndroidX Startup. */
        val TODAY = launcher() + RECEIVER +
            """<provider android:name="androidx.startup.InitializationProvider" """ +
            """android:authorities="$NS.debug.androidx-startup" android:exported="false" />"""

        /** The launcher activity, with [extra] added inside its intent filter. */
        fun launcher(extra: String = ""): String =
            """<activity android:name="$MAIN_ACTIVITY" android:exported="true" android:taskAffinity="">""" +
                """<intent-filter><action android:name="android.intent.action.MAIN" />""" +
                """<category android:name="android.intent.category.LAUNCHER" />""" +
                extra +
                "</intent-filter></activity>"

        /** A merged manifest: [components] inside `<application>`, [outside] before it. */
        fun manifest(components: String = TODAY, application: String = "", outside: String = ""): String = listOf(
            "<?xml version=\"1.0\" encoding=\"utf-8\"?>",
            "<manifest xmlns:android=\"$ANDROID\" package=\"$NS\">",
            outside,
            "<application android:label=\"Obhijatra\" $application>",
            components,
            "</application>",
            "</manifest>"
        ).joinToString("\n")

        fun variant(
            buildType: String,
            applicationId: String = if (buildType == "release") NS else "$NS.$buildType",
            debuggable: Boolean = buildType == "debug",
            aaptParameters: List<String> = emptyList(),
            module: String = "android/app"
        ) = ManifestRules.Variant(module, buildType, NS, applicationId, debuggable, aaptParameters)

        /** A fixture list: rows start on line 6. */
        fun listText(rows: List<String>): String =
            (listOf("# Test list", "", BEGIN, HEADER, SEPARATOR) + rows + END).joinToString("\n") + "\n"

        fun row(
            module: String = "android/app",
            buildTypes: String = "all",
            kind: String = "activity",
            component: String = "$NS.Extra",
            permissions: String = "-",
            actions: String = "-",
            categories: String = "-",
            data: String = "-",
            why: String = "A test row."
        ) = "| $module | $buildTypes | $kind | $component | $permissions | $actions | $categories | $data | $why |"

        /** A row as the rules print it for the debug build type. */
        fun found(
            kind: String = "activity",
            component: String,
            permissions: String = "-",
            actions: String = "-",
            categories: String = "-",
            data: String = "-"
        ) = row("android/app", "debug", kind, component, permissions, actions, categories, data, "?")

        fun unlisted(foundRow: String): String {
            val component = foundRow.split(" | ")[3]
            val kind = foundRow.split(" | ")[2]
            return "android/app debug: $kind $component is exported but not listed in " +
                "docs/security/exported-components.md: $foundRow"
        }

        fun listedButMissing(what: String, buildType: String = "debug"): String =
            "android/app $buildType: docs/security/exported-components.md lists $what, but the merged manifest " +
                "does not export it"

        fun noAffinity(name: String): String =
            "android/app debug: activity $name does not set android:taskAffinity=\"\" (IC-117)"
    }
}
