// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import android.Manifest
import android.content.pm.PackageManager
import android.os.Build
import androidx.test.core.app.ApplicationProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.filters.SdkSuppress
import androidx.test.platform.app.InstrumentationRegistry
import java.io.IOException
import java.net.InetSocketAddress
import java.net.Socket
import kotlin.time.Duration.Companion.seconds
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeFalse
import org.junit.Assume.assumeNotNull
import org.junit.Test
import org.junit.runner.RunWith

/**
 * Since Android 17 the app reaches a server in the same network only with a permission: whether Android really keeps it
 * from there, and whether the app finds out that this is the reason. The computer around an emulator has an address of
 * that kind. A connection is only opened, and nothing is sent: without encryption the app does not speak to it.
 * android/tools/first_path.sh says where on the computer something listens.
 */
@RunWith(AndroidJUnit4::class)
@SdkSuppress(minSdkVersion = Build.VERSION_CODES.CINNAMON_BUN)
class ClosedNetworkTest {
    private val app = ApplicationProvider.getApplicationContext<ObhijatraApp>()

    @Test
    fun aServerNearbyIsReachedOnlyWithThePermission() = runBlocking {
        val near = InstrumentationRegistry.getArguments().getString("near")
        assumeNotNull("Nobody has said where something listens nearby.", near)
        val (host, port) = near!!.split(':')
        assumeFalse("The app was installed with every permission.", isAllowed())
        val network = app.graph().phone.network

        assumeFalse("Android does not count the computer around this emulator as nearby.", reaches(host, port.toInt()))
        assertTrue("The app must know why", network.keepsAppFrom(host))

        InstrumentationRegistry.getInstrumentation().uiAutomation.grantRuntimePermission(app.packageName, PERMISSION)
        assertTrue("With the permission it is reached", reaches(host, port.toInt()))
        assertFalse(network.keepsAppFrom(host))
    }

    private fun isAllowed() = app.checkSelfPermission(PERMISSION) == PackageManager.PERMISSION_GRANTED

    private fun reaches(host: String, port: Int): Boolean = try {
        Socket().use { it.connect(InetSocketAddress(host, port), LIMIT.inWholeMilliseconds.toInt()) }
        true
    } catch (_: IOException) {
        false
    }

    private companion object {
        const val PERMISSION = Manifest.permission.ACCESS_LOCAL_NETWORK
        val LIMIT = 10.seconds
    }
}
