// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.android

import android.Manifest
import android.content.Context
import android.content.pm.PackageManager
import android.net.ConnectivityManager
import android.net.Network as SystemNetwork
import android.net.NetworkCapabilities
import android.net.RouteInfo
import android.os.Build
import io.github.obhijatra.app.sync.device.phone.Network
import io.github.obhijatra.app.sync.device.phone.NetworkFacts
import java.io.IOException
import java.net.Inet4Address
import java.net.InetAddress
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.async
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.withTimeoutOrNull

/** Somebody waits for the reason of a failure, so a name that is not found soon says nothing. */
private const val LOOK_UP_MS = 2000L

/** The network that Android uses for this app at the moment. Lives as long as the app. */
internal class AndroidNetwork(
    private val context: Context,
    private val version: Int = Build.VERSION.SDK_INT,
    private val lookUp: (SystemNetwork, String) -> Array<InetAddress> = SystemNetwork::getAllByName
) : Network {
    private val system = context.getSystemService(ConnectivityManager::class.java)
    private val lookUps = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val current = MutableStateFlow(now())

    override val facts: StateFlow<NetworkFacts> = current

    init {
        try {
            system.registerDefaultNetworkCallback(Listener())
        } catch (_: RuntimeException) {
            // Some phones with Android 11 refuse this at random (SecurityException). Then the app would never
            // hear of a change, so it takes a connection for granted and finds out by trying.
            current.value = NetworkFacts(offline = false, metered = true, id = UNKNOWN)
        }
    }

    /**
     * Since Android 17 an app that is built for it reaches the network around the phone only with a permission.
     * Mobile data and a VPN may use the same addresses, but are not meant.
     */
    override suspend fun keepsAppFrom(host: String): Boolean {
        if (version < Build.VERSION_CODES.CINNAMON_BUN) return false
        val answer = context.checkSelfPermission(Manifest.permission.ACCESS_LOCAL_NETWORK)
        if (answer == PackageManager.PERMISSION_GRANTED) return false
        val network = system.activeNetwork ?: return false
        val capabilities = system.getNetworkCapabilities(network) ?: return false
        if (elsewhere.any(capabilities::hasTransport)) return false
        val routes = system.getLinkProperties(network)?.routes.orEmpty()
        return addresses(network, host).any { to -> isLocal(to) || routes.any { it.leadsStraightTo(to) } }
    }

    /** Nothing can break off Android's search for a name, so it goes on for nobody when it takes too long. */
    private suspend fun addresses(network: SystemNetwork, host: String): List<InetAddress> {
        val search = lookUps.async {
            try {
                lookUp(network, host.trim('[', ']')).asList()
            } catch (_: IOException) {
                emptyList()
            }
        }
        return withTimeoutOrNull(LOOK_UP_MS) { search.await() }.orEmpty()
    }

    private fun now(): NetworkFacts {
        val network = system.activeNetwork ?: return none
        return facts(network, system.getNetworkCapabilities(network) ?: return none)
    }

    /** Android calls these one after the other, always on the same thread. */
    private inner class Listener : ConnectivityManager.NetworkCallback() {
        private var last = none

        /**
         * Android keeps the network from this app, to save data or the battery while nobody looks at it. The network
         * is still the same then, but nothing gets through.
         */
        private var isBlocked = false

        /** Whether it is blocked is told anew for every network, soon after this. */
        override fun onAvailable(network: SystemNetwork) {
            isBlocked = false
        }

        /** Android calls this for every new network, too, and also while it is blocked. */
        override fun onCapabilitiesChanged(network: SystemNetwork, capabilities: NetworkCapabilities) {
            last = facts(network, capabilities)
            tell()
        }

        override fun onBlockedStatusChanged(network: SystemNetwork, blocked: Boolean) {
            isBlocked = blocked
            tell()
        }

        /** Only called when no other network has taken over. */
        override fun onLost(network: SystemNetwork) {
            last = none
            tell()
        }

        private fun tell() {
            current.value = if (isBlocked) none else last
        }
    }

    private companion object {
        const val UNKNOWN = "unknown"
        val none = NetworkFacts(offline = true, metered = false, id = "")
        val elsewhere = listOf(NetworkCapabilities.TRANSPORT_CELLULAR, NetworkCapabilities.TRANSPORT_VPN)

        /** Not through a router: the address is one of the network itself, whatever it looks like. */
        fun RouteInfo.leadsStraightTo(address: InetAddress) = !isDefaultRoute && !hasGateway() && matches(address)

        /**
         * Android's own check of whether a network reaches the internet (VALIDATED) does not count: it asks
         * Google's servers, and an office network with only the organisation's server on it would fail it.
         */
        fun facts(network: SystemNetwork, capabilities: NetworkCapabilities): NetworkFacts =
            if (!capabilities.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)) {
                none
            } else {
                NetworkFacts(
                    offline = false,
                    metered = !capabilities.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_METERED),
                    id = network.networkHandle.toString()
                )
            }
    }
}

/**
 * Addresses that belong to the network around the phone wherever they are met, as Android counts them
 * (developer.android.com/privacy-and-security/local-network-permission, read on 27 December 2026).
 */
internal fun isLocal(address: InetAddress): Boolean {
    val (first, second) = address.address.map { it.toInt() and 0xFF }
    val isShared = if (address is Inet4Address) first == 100 && second in 64..127 else first == 0xFC || first == 0xFD
    return isShared || address.isSiteLocalAddress || address.isLinkLocalAddress
}
