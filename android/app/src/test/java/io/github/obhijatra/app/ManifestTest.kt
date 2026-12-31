// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import android.Manifest.permission
import android.content.Intent
import android.content.pm.ActivityInfo
import android.content.pm.ComponentInfo
import android.content.pm.PackageManager
import androidx.test.core.app.ApplicationProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import java.nio.ByteBuffer
import java.nio.ByteOrder
import java.util.zip.ZipFile
import org.junit.Assert.assertEquals
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.annotation.Config
import org.xmlpull.v1.XmlPullParser

/** What the libraries of a new version bring along must not come in unseen. */
@RunWith(AndroidJUnit4::class)
@Config(sdk = [36], application = MadeUpObhijatra::class)
class ManifestTest {
    private val app: MadeUpObhijatra = ApplicationProvider.getApplicationContext()
    private val all = PackageManager.GET_PERMISSIONS or PackageManager.GET_ACTIVITIES or PackageManager.GET_SERVICES or
        PackageManager.GET_RECEIVERS or PackageManager.GET_PROVIDERS or PackageManager.MATCH_DISABLED_COMPONENTS
    private val facts = app.packageManager.getPackageInfo(app.packageName, all)

    @Test
    fun asksForNoMoreThanItNeeds() {
        val asked = facts.requestedPermissions!!.toSet() - "${app.packageName}.DYNAMIC_RECEIVER_NOT_EXPORTED_PERMISSION"
        val needed = setOf(
            permission.INTERNET,
            permission.ACCESS_NETWORK_STATE,
            // Since Android 17, for a server in the same network as the phone. See AndroidNetwork.keepsAppFrom.
            permission.ACCESS_LOCAL_NETWORK,
            permission.CAMERA,
            permission.ACCESS_FINE_LOCATION,
            permission.ACCESS_COARSE_LOCATION,
            // To send what waits also after a restart of the phone.
            permission.RECEIVE_BOOT_COMPLETED
        )
        assertEquals(needed, asked)
    }

    @Test
    fun onlyTheWindowIsOpenToOtherApps() {
        val parts: List<ComponentInfo> =
            listOfNotNull(facts.activities, facts.services, facts.receivers, facts.providers)
                .flatMap { it.asList() }
        val open = parts.filter { it.exported }.map { it.name }.toSet()
        // Only Android itself may call the second.
        val expected = setOf(
            MainActivity::class.java.name,
            "androidx.work.impl.background.systemjob.SystemJobService"
        )
        assertEquals(expected, open)
        val jobs = facts.services!!.single { it.name.endsWith("SystemJobService") }
        assertEquals("android.permission.BIND_JOB_SERVICE", jobs.permission)
    }

    @Test
    fun aSharedTextFindsTheWindowAndALinkIsNotClaimed() {
        fun shownBy(intent: Intent) = app.packageManager
            .queryIntentActivities(intent.setPackage(app.packageName), PackageManager.MATCH_DEFAULT_ONLY)
            .map { it.activityInfo.name }
        assertEquals(listOf(MainActivity::class.java.name), shownBy(Intent(Intent.ACTION_SEND).setType("text/plain")))
        assertEquals(emptyList<String>(), shownBy(Intent(Intent.ACTION_SEND).setType("image/jpeg")))
        val link = android.net.Uri.parse("https://survey.example.org/collect/#e=x")
        assertEquals(emptyList<String>(), shownBy(Intent(Intent.ACTION_VIEW, link)))
    }

    @Test
    fun theWindowIsAloneAndTurnsAsItLikes() {
        val window = facts.activities!!.single { it.name == MainActivity::class.java.name }
        assertEquals(null, window.taskAffinity)
        assertEquals(ActivityInfo.LAUNCH_SINGLE_TASK, window.launchMode)
        assertEquals(ActivityInfo.SCREEN_ORIENTATION_UNSPECIFIED, window.screenOrientation)
    }

    /** The build demands only that the manifest names these two files, not what is in them. */
    @Test
    fun nothingGoesWithoutEncryptionButToThisPhoneItselfInTestBuilds() {
        val always = listOf("base-config cleartextTrafficPermitted=false", "certificates src=system")
        val inTests =
            listOf("domain-config cleartextTrafficPermitted=true", "domain includeSubdomains=false", "localhost")
        assertEquals(if (BuildConfig.DEBUG) always + inTests else always, saidIn(R.xml.network_security_config))
    }

    @Test
    fun nothingGoesIntoABackupOrToANewPhone() {
        val own = listOf("root", "file", "database", "sharedpref")
        val excluded = (own + "external" + own.map { "device_$it" }).map { "exclude domain=$it" }
        val all = excluded.map { "$it path=." }
        val ios = "cross-platform-transfer platform=ios"
        assertEquals(all + all + ios + all, saidIn(R.xml.data_extraction_rules))
    }

    /**
     * Others in a folder such as xml-bn or xml-v37, or under another name through a folder such as values-bn, ours or a
     * library's, would count on some phones. Android's table of resources has a part for every such kind of phone.
     */
    @Test
    fun theseFilesAreTheSameOnEveryPhone() {
        val bytes = ZipFile(app.packageResourcePath).use { zip ->
            zip.getInputStream(zip.getEntry("resources.arsc")).readBytes()
        }
        val table = ByteBuffer.wrap(bytes).order(ByteOrder.LITTLE_ENDIAN)
        val xml = R.xml.network_security_config shr 16 and 0xff
        var parts = 0
        // The header of the table; then packages (0x0200), which hold, among others, one part (0x0201) for each type of
        // resource and kind of phone.
        var at = 12
        while (at < table.limit()) {
            val kind = table.getShort(at).toInt()
            if (kind == 0x0201 && table.get(at + 8).toInt() == xml) parts++
            // Into a package, but past everything else.
            at += if (kind == 0x0200) table.getShort(at + 2).toInt() else table.getInt(at + 4)
        }
        assertEquals("kinds of phones with their own res/xml", 1, parts)
    }

    /** Every element with its attributes, one after the other, and every text. */
    private fun saidIn(file: Int): List<String> = buildList {
        val xml = app.resources.getXml(file)
        while (xml.next() != XmlPullParser.END_DOCUMENT) {
            if (xml.eventType == XmlPullParser.TEXT) add(xml.text)
            if (xml.eventType != XmlPullParser.START_TAG) continue
            val attributes =
                (0 until xml.attributeCount).map { "${xml.getAttributeName(it)}=${xml.getAttributeValue(it)}" }
            if (attributes.isNotEmpty()) add("${xml.name} ${attributes.joinToString(" ")}")
        }
    }
}
