// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.android

import android.Manifest
import android.app.Application
import android.net.ConnectivityManager
import android.net.IpPrefix
import android.net.LinkProperties
import android.net.Network
import android.net.NetworkCapabilities.TRANSPORT_CELLULAR
import android.net.NetworkCapabilities.TRANSPORT_VPN
import android.net.NetworkCapabilities.TRANSPORT_WIFI
import android.net.RouteInfo
import android.os.Build
import androidx.test.core.app.ApplicationProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import java.net.InetAddress
import java.net.UnknownHostException
import java.util.concurrent.CountDownLatch
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config
import org.robolectric.shadows.ShadowNetworkCapabilities
import org.robolectric.util.ReflectionHelpers
import org.robolectric.util.ReflectionHelpers.ClassParameter

/** Whether Android 17 keeps the app from a server because it is in the same network as the phone. */
@RunWith(AndroidJUnit4::class)
@Config(sdk = [36])
class ClosedNetworkTest {
    private val context = ApplicationProvider.getApplicationContext<Application>()
    private val system = context.getSystemService(ConnectivityManager::class.java)
    private val here = checkNotNull(system.activeNetwork)
    private val asked = mutableListOf<Pair<Network, String>>()

    /** What the names of servers lead to. */
    private var found: () -> List<String> = { listOf("192.168.1.10") }

    private fun network(version: Int = Build.VERSION_CODES.CINNAMON_BUN) =
        AndroidNetwork(context, version) { network, host ->
            asked += network to host
            found().map(InetAddress::getByName).toTypedArray()
        }

    private fun on(vararg transports: Int) {
        val capabilities = ShadowNetworkCapabilities.newInstance()
        transports.forEach { shadowOf(capabilities).addTransportType(it) }
        shadowOf(system).setNetworkCapabilities(here, capabilities)
    }

    private fun isClosed(network: AndroidNetwork = network()) =
        runBlocking { network.keepsAppFrom("server.example.org") }

    @Test
    fun aServerInTheSameNetworkIsClosedUntilThePersonAllowsIt() {
        on(TRANSPORT_WIFI)
        assertTrue(isClosed())
        assertEquals(listOf(here to "server.example.org"), asked)
        shadowOf(context).grantPermissions(Manifest.permission.ACCESS_LOCAL_NETWORK)
        assertFalse(isClosed())
        assertEquals("Nothing is looked up for nothing", 1, asked.size)
    }

    @Test
    fun olderPhonesKeepNobodyFromIt() {
        on(TRANSPORT_WIFI)
        assertFalse(isClosed(network(Build.VERSION_CODES.BAKLAVA)))
        assertEquals(0, asked.size)
    }

    @Test
    fun aServerOnTheInternetIsNotMeant() {
        on(TRANSPORT_WIFI)
        found = { listOf("203.0.113.7", "2001:db8::7") }
        assertFalse(isClosed())
        found = { throw UnknownHostException("server.example.org") }
        assertFalse(isClosed())
    }

    @Test
    fun mobileDataAndAVpnMayUseTheSameAddresses() {
        for (elsewhere in listOf(intArrayOf(TRANSPORT_CELLULAR), intArrayOf(TRANSPORT_WIFI, TRANSPORT_VPN))) {
            on(*elsewhere)
            assertFalse(isClosed())
        }
        shadowOf(system).setDefaultNetworkActive(false)
        shadowOf(system).setActiveNetworkInfo(null)
        assertFalse(isClosed())
    }

    @Test
    fun aPublicAddressCanBeOneOfTheNetworkItself() {
        on(TRANSPORT_WIFI)
        found = { listOf("2001:db8:1::10") }
        shadowOf(system).setLinkProperties(here, routes("2001:db8:1::/64" to null, "::/0" to "fe80::1"))
        assertTrue(isClosed())
        shadowOf(system).setLinkProperties(here, routes("2001:db8:2::/64" to null, "::/0" to "fe80::1"))
        assertFalse(isClosed())
    }

    @Test
    fun aNameThatIsNotFoundInTimeSaysNothing() {
        on(TRANSPORT_WIFI)
        val end = CountDownLatch(1)
        found = {
            end.await()
            listOf("192.168.1.10")
        }
        assertFalse(isClosed())
        end.countDown()
    }

    @Test
    fun theAddressesOfALocalNetwork() {
        val local = "10.0.2.2 172.16.0.1 172.31.255.1 192.168.1.10 169.254.3.4 100.64.0.1 100.127.9.9 " +
            "fe80::1 fd12:3456::1 fc00::1"
        val public = "9.9.9.9 172.32.0.1 192.169.1.1 100.63.0.1 100.128.0.1 2001:db8::1 203.0.113.7 127.0.0.1 ::1"

        fun of(them: String) = them.split(' ').filter { isLocal(InetAddress.getByName(it)) }.joinToString(" ")
        assertEquals(local, of(local))
        assertEquals("", of(public))
    }

    /** Android makes these from what the router tells the phone; an app cannot. */
    private fun routes(vararg all: Pair<String, String?>) = LinkProperties().apply {
        interfaceName = "wlan0"
        for ((prefix, gateway) in all) {
            val to = ReflectionHelpers.callConstructor(IpPrefix::class.java, ClassParameter(String::class.java, prefix))
            addRoute(
                ReflectionHelpers.callConstructor(
                    RouteInfo::class.java,
                    ClassParameter(IpPrefix::class.java, to),
                    ClassParameter(InetAddress::class.java, gateway?.let(InetAddress::getByName)),
                    ClassParameter(String::class.java, "wlan0")
                )
            )
        }
    }
}
