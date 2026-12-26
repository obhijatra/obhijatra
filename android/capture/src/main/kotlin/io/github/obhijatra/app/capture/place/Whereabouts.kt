// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.place

import android.Manifest
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.PackageManager
import android.location.Location
import android.location.LocationListener
import android.location.LocationManager
import android.location.LocationRequest
import android.os.Build
import android.os.Bundle
import android.os.Looper
import android.os.SystemClock
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.channels.awaitClose
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.callbackFlow
import kotlinx.coroutines.flow.conflate
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.flowOn

/** What is known about where the phone is. */
sealed interface PlaceState {
    /** Ask for it with [io.github.obhijatra.app.capture.permission.PermissionGate], then watch again. */
    data object NotAllowed : PlaceState

    /** The person lets the app know only roughly where they are, which is no use for an answer. */
    data object OnlyApproximate : PlaceState

    /** Location is switched off for the whole phone; see [LocationSwitchedOff]. */
    data object SwitchedOff : PlaceState

    /** This phone has nothing that could tell the place exactly. */
    data object NotPossible : PlaceState

    data object Searching : PlaceState

    data class Found(val fix: Fix) : PlaceState
}

/**
 * Where the phone is, from Android's own service: the satellites and, on Android 12 and newer, what the phone itself
 * makes of all it knows. No other company's service is asked.
 */
class Whereabouts(private val context: Context) {
    private val service = context.getSystemService(LocationManager::class.java)

    /**
     * Fixes for as long as somebody collects; the first is often a poor one and better ones follow. Nothing runs
     * before or after that, so collect only while the screen is in front (collectAsStateWithLifecycle).
     *
     * Switching location on or off is noticed at once. A permission is looked at only at the start: collect anew
     * after it was given.
     */
    fun watch(): Flow<PlaceState> = callbackFlow {
        val search = Search { trySend(it) }
        val switched = object : BroadcastReceiver() {
            override fun onReceive(context: Context, intent: Intent) = search.start()
        }
        context.registerReceiver(switched, IntentFilter(LocationManager.MODE_CHANGED_ACTION))
        search.start()
        awaitClose {
            context.unregisterReceiver(switched)
            search.stop()
        }
    }.flowOn(Dispatchers.Main.immediate).conflate().distinctUntilChanged()

    /** The state before anything was searched for, or null when nothing stands in the way. */
    private fun obstacle(): PlaceState? = when {
        !allowed(Manifest.permission.ACCESS_FINE_LOCATION) ->
            if (allowed(Manifest.permission.ACCESS_COARSE_LOCATION)) {
                PlaceState.OnlyApproximate
            } else {
                PlaceState.NotAllowed
            }

        !service.isLocationEnabled -> PlaceState.SwitchedOff

        providers().isEmpty() -> PlaceState.NotPossible

        else -> null
    }

    private fun allowed(permission: String) =
        context.checkSelfPermission(permission) == PackageManager.PERMISSION_GRANTED

    private fun providers(): List<String> {
        val known = service.allProviders
        return listOfNotNull(
            LocationManager.GPS_PROVIDER,
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) LocationManager.FUSED_PROVIDER else null
        ).filter(known::contains)
    }

    /** One run of asking the providers. */
    private inner class Search(private val tell: (PlaceState) -> Unit) : LocationListener {
        private var best: Location? = null

        fun start() {
            stop()
            val obstacle = obstacle()
            tell(obstacle ?: PlaceState.Searching)
            if (obstacle != null) return
            try {
                providers().forEach(::listenTo)
            } catch (_: SecurityException) {
                // Taken away in the meantime.
                tell(PlaceState.NotAllowed)
            }
        }

        @Throws(SecurityException::class)
        private fun listenTo(provider: String) {
            if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                val request = LocationRequest.Builder(EVERY).setQuality(LocationRequest.QUALITY_HIGH_ACCURACY).build()
                service.requestLocationUpdates(provider, request, context.mainExecutor, this)
            } else {
                service.requestLocationUpdates(provider, EVERY, 0f, this, Looper.getMainLooper())
            }
        }

        fun stop() {
            service.removeUpdates(this)
            best = null
        }

        override fun onLocationChanged(location: Location) {
            if (!isWorthTelling(location, best, SystemClock.elapsedRealtimeNanos())) return
            best = location
            tell(PlaceState.Found(location.toFix()))
        }

        // Android 10 calls these three and has nothing to fall back on where they are missing.
        override fun onProviderEnabled(provider: String) = Unit

        override fun onProviderDisabled(provider: String) = Unit

        @Deprecated("Needed on Android 10")
        override fun onStatusChanged(provider: String, status: Int, extras: Bundle?) = Unit
    }

    private companion object {
        /** Milliseconds between two fixes. */
        const val EVERY = 1000L
    }
}

private const val FRESH_NANOS = 5_000_000_000L

/**
 * Some phones begin with a place they remember from earlier, which may be another village. And with two providers
 * the poorer one must not take the place of a good fix that is still fresh.
 */
internal fun isWorthTelling(next: Location, best: Location?, now: Long): Boolean {
    if (now - next.elapsedRealtimeNanos > FRESH_NANOS) return false
    if (best == null || next.provider == best.provider || !best.hasAccuracy()) return true
    val stale = next.elapsedRealtimeNanos - best.elapsedRealtimeNanos > FRESH_NANOS
    return stale || (next.hasAccuracy() && next.accuracy <= best.accuracy)
}
