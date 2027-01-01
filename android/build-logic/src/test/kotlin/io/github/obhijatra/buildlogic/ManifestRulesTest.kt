// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.buildlogic

import java.io.File
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * The rules for merged manifests, with made-up ones. [today] is made from the reviewed lists themselves, so nothing here
 * has to be changed when a row is added there; each trap changes one thing in it.
 */
class ManifestRulesTest {
    /** Gradle runs these tests in android/build-logic. */
    private val lists = ReviewedList.entries.associateWith { it.read(File("../../${it.path}").readText()) }

    // ---- What is right

    @Test
    fun aManifestLikeTheListsPassesInEveryBuildType() {
        assertEquals(emptyList<String>(), problems(today("debug", application = DEBUGGABLE), variant("debug")))
        for (type in listOf("release", "shrunk")) {
            assertEquals(emptyList<String>(), problems(today(type), variant(type)))
        }
    }

    @Test
    fun partsThatOnlyThisAppCanOpenNeedNoRow() {
        val closed = """<provider android:name=".Files" android:authorities="$NS.files" />""" +
            """<provider android:name=".Filtered" android:authorities="$NS.filtered">$FILTER</provider>""" +
            """<receiver android:name=".Quiet" />""" +
            """<service android:name=".Closed" android:exported="false">$FILTER</service>"""
        assertEquals(emptyList<String>(), problems(today(parts = closed)))
    }

    // ---- Parts that other apps can open

    @Test
    fun trapPartThatOtherAppsCanOpen() {
        assertAdded("activity | $NS.Extra | - | - | - | -", """<activity android:name=".Extra" $OPEN $ALONE />""")
        // The row says what an alias opens: with another target it is another one.
        assertAdded(
            "activity-alias of $NS.Locked | $NS.Alias | - | - | - | -",
            """<activity-alias android:name=".Alias" android:targetActivity=".Locked" $OPEN />"""
        )
        assertAdded("receiver | other.Full | - | - | - | -", """<receiver android:name="other.Full" $OPEN />""")
        assertAdded("service | $NS.Bare | - | - | - | -", """<service android:name="Bare" $OPEN />""")
        assertAdded("provider | $NS.Files | - | - | - | -", """<provider android:name=".Files" $OPEN />""")
        // Android opens it because of its filter, without the attribute.
        assertAdded("service | $NS.Sync | - | $NS.DO | - | -", """<service android:name=".Sync">$FILTER</service>""")
    }

    @Test
    fun trapFilterThatIsChanged() {
        val gone = "not in the merged manifest, but in line"
        val first = key(ReviewedList.EXPORTED) { "category.LAUNCHER" in it }
        val changes = mapOf(
            """<action android:name="android.intent.action.VIEW" />""" to
                first.replace("action.MAIN", "action.MAIN, android.intent.action.VIEW"),
            """<category android:name="android.intent.category.BROWSABLE" />""" to
                first.replace("android.intent.category", "android.intent.category.BROWSABLE, android.intent.category"),
            """<data android:scheme="content" android:mimeType="a|b c" />""" to
                first.removeSuffix("-") + "mimeType=a%7Cb%20c scheme=content"
        )
        for ((element, key) in changes) {
            val main = """<action android:name="android.intent.action.MAIN" />"""
            val changed = problems(today().replace(main, main + element))
            assertEquals(changed.toString(), 2, changed.size)
            assertEquals("not in ${ReviewedList.EXPORTED.path}: | android/app | release | $key | ? |", changed[0])
            assertTrue(changed[1], changed[1].startsWith(gone) && changed[1].endsWith(first))
        }
    }

    @Test
    fun trapPermissionThatGuardsAPartIsGone() {
        val guarded = key(ReviewedList.EXPORTED) { "| permission=" in it }
        val permission = guarded.substringAfter("| permission=").substringBefore(" ")
        val changed = problems(today().replace(""" android:permission="$permission"""", ""))
        assertEquals(changed.toString(), 2, changed.size)
        assertTrue(changed[0], "not in ${ReviewedList.EXPORTED.path}" in changed[0])
        assertTrue(changed[1], changed[1].endsWith(guarded))
    }

    @Test
    fun trapPartOfAStoreThatIsOpenToOthers() {
        val store = """<provider android:name=".Files" android:exported="false"><path-permission /></provider>"""
        val expected = "a <path-permission> element; it lets others past a part's permission"
        assertEquals(listOf(expected), problems(today(parts = store)))
    }

    @Test
    fun trapExportedThatIsNeitherTrueNorFalse() {
        // Android's tools take "True" and " true" for true as well.
        for (value in listOf("True", " true", "1", "@bool/exported", "")) {
            val odd = """<receiver android:name=".Odd" android:exported="$value">$FILTER</receiver>"""
            assertEquals(listOf("receiver $NS.Odd has android:exported=\"$value\""), problems(today(parts = odd)))
        }
    }

    // ---- Permissions, features and questions about other apps

    @Test
    fun trapOnePermissionMore() {
        val list = ReviewedList.REQUESTS
        for ((element, key) in mapOf(
            """<uses-permission android:name="a.RECORD" />""" to "uses-permission | a.RECORD | -",
            """<uses-permission android:name="a.RECORD" android:maxSdkVersion="28" />""" to
                "uses-permission | a.RECORD | maxSdkVersion=28",
            """<uses-permission-sdk-23 android:name="a.RECORD" />""" to "uses-permission-sdk-23 | a.RECORD | -",
            """<uses-permission-sdk-m android:name="a.RECORD" />""" to "uses-permission-sdk-m | a.RECORD | -",
            """<permission android:name="$NS.OWN" android:protectionLevel="signature" />""" to
                "permission | \${applicationId}.OWN | protectionLevel=signature",
            """<uses-feature android:name="a.camera" />""" to "uses-feature | a.camera | -",
            """<uses-feature android:name="a.camera" android:required="true" />""" to
                "uses-feature | a.camera | required=true",
            """<uses-feature android:glEsVersion="0x00030000" />""" to "uses-feature | - | glEsVersion=0x00030000",
            """<queries><package android:name="other.app" /></queries>""" to "queries package | other.app | -",
            """<queries><intent><action android:name="a.VIEW" /><data android:scheme="geo" /></intent></queries>""" to
                "queries intent | - | action.name=a.VIEW data.scheme=geo"
        )) {
            val row = "| android/app | release | $key | ? | ? |"
            assertEquals(listOf("not in ${list.path}: $row"), problems(today(before = element)))
        }
        val notNeeded = """<uses-feature android:name="a.camera" android:required="false" />"""
        assertEquals(emptyList<String>(), problems(today(before = notNeeded)))
    }

    @Test
    fun trapPermissionThatIsGoneOrHasOtherLimits() {
        val camera = """<uses-permission android:name="android.permission.CAMERA" />"""
        val gone = problems(today().replace(camera, ""))
        assertEquals(gone.toString(), 1, gone.size)
        assertTrue(gone[0], gone[0].endsWith("permissions.md: uses-permission | android.permission.CAMERA | -"))
        val limited = problems(today().replace(camera, camera.replace("/>", """android:maxSdkVersion="28" />""")))
        assertEquals(limited.toString(), 2, limited.size)
    }

    // ---- Settings of the whole app

    @Test
    fun trapBackupOrEncryptionSetOtherwise() {
        val right = today()
        for ((name, value) in ManifestRules.settings) {
            val now = "android:$name=\"$value\""
            if (value == null) {
                val added = right.replace("<application ", "<application android:$name=\"true\" ")
                assertEquals(listOf("android:$name is \"true\"; it has to be left out"), problems(added))
            } else {
                val other = right.replace(now, "android:$name=\"other\"")
                assertEquals(listOf("android:$name is \"other\"; it has to be \"$value\""), problems(other))
                val without = right.replace(now, "")
                assertEquals(listOf("android:$name is missing; it has to be \"$value\""), problems(without))
            }
        }
    }

    @Test
    fun trapLargeHeapInAnyForm() {
        for (value in listOf("false", "true", "")) {
            assertEquals(
                listOf("android:largeHeap is set"),
                problems(today(application = """android:largeHeap="$value""""))
            )
        }
    }

    @Test
    fun trapActivityThatOtherAppsCanPutTheirScreensOver() {
        for (affinity in listOf("", """android:taskAffinity="$NS.other"""", """taskAffinity="" """)) {
            val part = """<activity android:name=".Extra" android:exported="false" $affinity />"""
            val expected = "activity $NS.Extra does not set android:taskAffinity=\"\""
            assertEquals(affinity, listOf(expected), problems(today(parts = part)))
        }
    }

    @Test
    fun trapDebuggableInAnyOtherBuildThanDebug() {
        // Whatever is not exactly "false" may be true for Android's tools.
        for (value in listOf("true", " TRUE ", "@bool/x", "1")) {
            assertEquals(
                listOf("debuggable by the merged manifest; only the debug build may be"),
                problems(today(application = """android:debuggable="$value""""))
            )
        }
        assertEquals(emptyList<String>(), problems(today(application = """android:debuggable="false"""")))
        assertEquals(
            listOf("debuggable by the build type; only the debug build may be"),
            problems(today(), variant("release").copy(debuggable = true))
        )
        assertEquals(
            listOf("debuggable by aapt2 --debug-mode; only the debug build may be"),
            problems(today(), variant("release").copy(aaptParameters = listOf("--x", "--debug-mode")))
        )
    }

    @Test
    fun trapDebuggableWithoutTheIdOfATestApp() {
        val today = today("debug", application = DEBUGGABLE)
        for (id in listOf(NS, "${NS}debug", "$NS.debug.extra")) {
            assertEquals(
                listOf("debuggable, but $id is not the ID of a test app (.debug, .testlab)"),
                problems(today.replace("$NS.debug", id), variant("debug").copy(applicationId = id))
            )
        }
        val testLab = "$NS.testlab"
        assertEquals(
            emptyList<String>(),
            problems(today.replace("$NS.debug", testLab), variant("debug").copy(applicationId = testLab))
        )
    }

    @Test
    fun trapOpenToToolsThatMeasure() {
        val expected = listOf("a <profileable> element; no build is open to tools that measure")
        assertEquals(expected, problems(today(parts = """<profileable android:shell="false" />""")))
        assertEquals(expected, problems(today(before = "<profileable />")))
    }

    // ---- Manifests that are not what they seem

    @Test
    fun trapElementInAnotherNamespace() {
        // Android's tools keep it, and Android may read it by its local name.
        val hidden = """<x:activity xmlns:x="urn:made-up" android:name=".Hidden" $OPEN $ALONE />"""
        assertEquals(
            listOf(
                "the element <x:activity> is in a namespace that these rules do not read",
                "not in ${ReviewedList.EXPORTED.path}: " +
                    "| android/app | release | activity | $NS.Hidden | - | - | - | - | ? |"
            ),
            problems(today(parts = hidden))
        )
        val permission = """<x:uses-permission xmlns:x="urn:made-up" android:name="a.RECORD" />"""
        assertEquals(2, problems(today(before = permission)).size)
    }

    @Test
    fun trapManifestThatCannotBeRead() {
        val entity = "<!DOCTYPE manifest [<!ENTITY secret SYSTEM \"file:///etc/hosts\">]><manifest>&secret;</manifest>"
        val strange = listOf("<manifest>", "not XML at all", "", "<application />", "<x:manifest xmlns:x='y' />")
        for (text in strange + entity) {
            val found = problems(text)
            assertEquals(text, 1, found.size)
            assertTrue(found.single(), found.single().startsWith("the merged manifest cannot be read: "))
        }
        val twice = today().replace("</manifest>", "<application /></manifest>")
        assertTrue("there is not one <application>" in problems(twice))
    }

    // ---- Helpers

    private fun problems(manifest: String, variant: ManifestRules.Variant = variant("release")): List<String> =
        ManifestRules.check(manifest, lists, variant).problems

    /** Exactly one problem more than today: this part, as the row that the list has not got. */
    private fun assertAdded(key: String, part: String) {
        val row = "| android/app | release | $key | ? |"
        assertEquals(listOf("not in ${ReviewedList.EXPORTED.path}: $row"), problems(today(parts = part)))
    }

    private fun key(list: ReviewedList, which: (String) -> Boolean): String =
        lists.getValue(list).map { it.key }.first(which)

    private fun variant(buildType: String) =
        ManifestRules.Variant("android/app", buildType, NS, id(buildType), buildType == "debug")

    private fun id(buildType: String) = if (buildType == "debug") "$NS.debug" else NS

    /** A merged manifest with all that the lists say for this build type, and more in three places. */
    private fun today(
        buildType: String = "release",
        before: String = "",
        application: String = "",
        parts: String = ""
    ): String {
        fun keys(list: ReviewedList) =
            lists.getValue(list).filter { it.isFor("android/app", buildType) }.map { it.key.split(" | ") }

        val requests = keys(ReviewedList.REQUESTS).joinToString("\n") { (element, name, limits) ->
            check(' ' !in element) { "teach this test how to write <$element>" }
            "<$element android:name=\"${name.replace("\${applicationId}", id(buildType))}\"${attributes(limits)} />"
        }
        val exported = keys(ReviewedList.EXPORTED).groupBy { it.take(3) }.map { (part, filters) ->
            val (kind, name, permission) = part
            check(' ' !in kind) { "teach this test how to write <$kind>" }
            val all = filters.map { it.drop(3) }.filter { it != listOf("-", "-", "-") }
            "<$kind android:name=\"$name\" $OPEN $ALONE${attributes(permission)}>" +
                all.joinToString("", transform = ::filter) +
                "</$kind>"
        }.joinToString("\n")
        val settings =
            ManifestRules.settings.filterValues { it != null }.map { (name, value) -> " android:$name=\"$value\"" }
        return """
            |<?xml version="1.0" encoding="utf-8"?>
            |<manifest xmlns:android="${ManifestRules.ANDROID_NS}">
            |$requests
            |$before
            |<application ${settings.joinToString("")} $application>
            |$exported
            |$parts
            |</application>
            |</manifest>
        """.trimMargin()
    }

    private fun filter(cells: List<String>): String {
        fun each(cell: String, separator: String) = if (cell == "-") emptyList() else cell.split(separator)
        val (actions, categories, data) = cells
        return "<intent-filter>" + each(actions, ", ").joinToString("") { "<action android:name=\"$it\" />" } +
            each(categories, ", ").joinToString("") { "<category android:name=\"$it\" />" } +
            each(data, "; ").joinToString("") { "<data${attributes(it)} />" } + "</intent-filter>"
    }

    private fun attributes(cell: String): String = if (cell == "-") {
        ""
    } else {
        cell.split(" ").joinToString("") { word ->
            " android:${word.substringBefore("=")}=\"${word.substringAfter("=")}\""
        }
    }

    private companion object {
        const val NS = "io.github.obhijatra.app"
        const val OPEN = "android:exported=\"true\""
        const val ALONE = "android:taskAffinity=\"\""
        const val DEBUGGABLE = "android:debuggable=\"true\""
        const val FILTER = "<intent-filter><action android:name=\"$NS.DO\" /></intent-filter>"
    }
}
