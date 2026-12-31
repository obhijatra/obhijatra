// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.android

import android.app.Application
import android.net.ConnectivityManager
import android.net.Network
import android.net.NetworkCapabilities
import android.net.NetworkCapabilities.NET_CAPABILITY_INTERNET
import android.net.NetworkCapabilities.NET_CAPABILITY_NOT_METERED
import androidx.test.core.app.ApplicationProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import io.github.obhijatra.app.sync.device.phone.NetworkFacts
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config
import org.robolectric.annotation.Implementation
import org.robolectric.annotation.Implements
import org.robolectric.shadows.ShadowConnectivityManager
import org.robolectric.shadows.ShadowNetwork
import org.robolectric.shadows.ShadowNetworkCapabilities

@RunWith(AndroidJUnit4::class)
@Config(sdk = [36])
class AndroidNetworkTest {
    private val context = ApplicationProvider.getApplicationContext<Application>()
    private val system = context.getSystemService(ConnectivityManager::class.java)
    private val none = NetworkFacts(offline = true, metered = false, id = "")

    private fun capabilities(vararg what: Int): NetworkCapabilities = ShadowNetworkCapabilities.newInstance().also {
        what.forEach(shadowOf(it)::addCapability)
    }

    private fun tell(what: ConnectivityManager.NetworkCallback.() -> Unit) =
        shadowOf(system).networkCallbacks.forEach(what)

    @Test
    fun theFactsFollowTheNetwork() {
        shadowOf(system).setDefaultNetworkActive(false)
        shadowOf(system).setActiveNetworkInfo(null)
        val facts = AndroidNetwork(context).facts
        assertEquals(none, facts.value)

        val wifi: Network = ShadowNetwork.newInstance(7)
        tell { onCapabilitiesChanged(wifi, capabilities(NET_CAPABILITY_INTERNET, NET_CAPABILITY_NOT_METERED)) }
        val onWifi = facts.value
        assertEquals(NetworkFacts(offline = false, metered = false, id = onWifi.id), onWifi)
        assertNotEquals("", onWifi.id)

        val mobile: Network = ShadowNetwork.newInstance(8)
        tell { onCapabilitiesChanged(mobile, capabilities(NET_CAPABILITY_INTERNET)) }
        assertEquals(NetworkFacts(offline = false, metered = true, id = facts.value.id), facts.value)
        assertNotEquals(onWifi.id, facts.value.id)

        tell { onCapabilitiesChanged(mobile, capabilities(NET_CAPABILITY_NOT_METERED)) }
        assertEquals("A network without the internet is none", none, facts.value)

        tell { onCapabilitiesChanged(wifi, capabilities(NET_CAPABILITY_INTERNET, NET_CAPABILITY_NOT_METERED)) }
        assertEquals(onWifi, facts.value)
        tell { onLost(wifi) }
        assertEquals(none, facts.value)
    }

    @Test
    fun aNetworkThatAndroidKeepsFromTheAppIsNone() {
        val facts = AndroidNetwork(context).facts
        val free = capabilities(NET_CAPABILITY_INTERNET, NET_CAPABILITY_NOT_METERED)
        val wifi: Network = ShadowNetwork.newInstance(7)
        tell { onAvailable(wifi) }
        tell { onCapabilitiesChanged(wifi, free) }
        tell { onBlockedStatusChanged(wifi, false) }
        val onWifi = facts.value
        assertEquals(NetworkFacts(offline = false, metered = false, id = "${wifi.networkHandle}"), onWifi)

        tell { onBlockedStatusChanged(wifi, true) }
        assertEquals(none, facts.value)
        tell { onCapabilitiesChanged(wifi, capabilities(NET_CAPABILITY_INTERNET)) }
        assertEquals("What changes meanwhile does not open it", none, facts.value)
        tell { onBlockedStatusChanged(wifi, false) }
        assertEquals("and is not forgotten", onWifi.copy(metered = true), facts.value)
    }

    @Test
    fun aBlockEndsWithItsNetwork() {
        val facts = AndroidNetwork(context).facts
        val wifi: Network = ShadowNetwork.newInstance(7)
        tell { onCapabilitiesChanged(wifi, capabilities(NET_CAPABILITY_INTERNET)) }
        tell { onBlockedStatusChanged(wifi, true) }
        val mobile: Network = ShadowNetwork.newInstance(8)
        tell { onAvailable(mobile) }
        tell { onCapabilitiesChanged(mobile, capabilities(NET_CAPABILITY_INTERNET)) }
        assertEquals("${mobile.networkHandle}", facts.value.id)
        tell { onBlockedStatusChanged(mobile, true) }
        tell { onLost(mobile) }
        tell { onBlockedStatusChanged(mobile, false) }
        assertEquals(none, facts.value)
    }

    @Test
    fun theFactsAreRightFromTheStart() {
        val network = checkNotNull(system.activeNetwork)
        shadowOf(system).setNetworkCapabilities(network, capabilities(NET_CAPABILITY_INTERNET))
        val facts = AndroidNetwork(context).facts.value
        assertEquals(NetworkFacts(offline = false, metered = true, id = network.networkHandle.toString()), facts)
    }

    @Test
    @Config(shadows = [RefusingConnectivityManager::class])
    fun aPhoneThatTellsNothingIsTakenForConnected() {
        assertEquals(NetworkFacts(offline = false, metered = true, id = "unknown"), AndroidNetwork(context).facts.value)
    }

    @Implements(ConnectivityManager::class)
    class RefusingConnectivityManager : ShadowConnectivityManager() {
        @Implementation
        override fun registerDefaultNetworkCallback(callback: ConnectivityManager.NetworkCallback): Unit =
            throw SecurityException("Package android does not belong to 10123")
    }
}
