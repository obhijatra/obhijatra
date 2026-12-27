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
        // Only Android itself may call the second. Tests have an empty window that no real app has.
        val always = setOf(
            MainActivity::class.java.name,
            "androidx.work.impl.background.systemjob.SystemJobService"
        )
        val inTests = "androidx.activity.ComponentActivity"
        assertEquals(if (BuildConfig.DEBUG) always + inTests else always, open)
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

    @Test
    fun nothingGoesWithoutEncryptionButToThisPhoneItselfInTestBuilds() {
        val rules = app.resources.getXml(R.xml.network_security_config)
        val said = buildList {
            while (rules.next() != XmlPullParser.END_DOCUMENT) {
                if (rules.eventType == XmlPullParser.TEXT) add(rules.text)
                if (rules.eventType != XmlPullParser.START_TAG) continue
                for (i in 0 until rules.attributeCount) {
                    add("${rules.name} ${rules.getAttributeName(i)}=${rules.getAttributeValue(i)}")
                }
            }
        }
        val always = listOf("base-config cleartextTrafficPermitted=false", "certificates src=system")
        val inTests =
            listOf("domain-config cleartextTrafficPermitted=true", "domain includeSubdomains=false", "localhost")
        assertEquals(if (BuildConfig.DEBUG) always + inTests else always, said)
    }
}
