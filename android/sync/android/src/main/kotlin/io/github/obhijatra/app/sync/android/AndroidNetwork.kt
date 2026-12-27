// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.android

import android.content.Context
import android.net.ConnectivityManager
import android.net.Network as SystemNetwork
import android.net.NetworkCapabilities
import io.github.obhijatra.app.sync.device.phone.Network
import io.github.obhijatra.app.sync.device.phone.NetworkFacts
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow

/** The network that Android uses for this app at the moment. Lives as long as the app. */
internal class AndroidNetwork(context: Context) : Network {
    private val system = context.getSystemService(ConnectivityManager::class.java)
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
