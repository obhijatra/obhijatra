// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.place

import android.Manifest.permission.ACCESS_COARSE_LOCATION
import android.Manifest.permission.ACCESS_FINE_LOCATION
import android.app.Application
import android.content.Context
import android.location.Location
import android.location.LocationManager
import android.location.LocationManager.FUSED_PROVIDER
import android.location.LocationManager.GPS_PROVIDER
import android.location.LocationRequest
import android.os.Looper
import android.os.SystemClock
import androidx.test.core.app.ApplicationProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import java.time.Duration
import java.time.Instant
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config
import org.robolectric.shadows.ShadowSystemClock

@RunWith(AndroidJUnit4::class)
@Config(sdk = [36])
class WhereaboutsTest {
    private val context: Context = ApplicationProvider.getApplicationContext()
    private val service = shadowOf(context.getSystemService(LocationManager::class.java))
    private val scope = CoroutineScope(Dispatchers.Main)
    private val seen = mutableListOf<PlaceState>()

    @Before
    fun switchedOnAndAllowed() {
        shadowOf(context as Application).grantPermissions(ACCESS_FINE_LOCATION, ACCESS_COARSE_LOCATION)
        service.setLocationEnabled(true)
        listOf(GPS_PROVIDER, FUSED_PROVIDER).forEach { service.setProviderEnabled(it, true) }
    }

    @After
    fun stop() = scope.cancel()

    private fun settle() = shadowOf(Looper.getMainLooper()).idle()

    private fun watch() {
        scope.launch { Whereabouts(context).watch().collect(seen::add) }
        settle()
    }

    /** A second later than what came before, as real fixes do. */
    private fun arrives(provider: String, metres: Float, ageMillis: Long = 0, change: Location.() -> Unit = {}) {
        ShadowSystemClock.advanceBy(Duration.ofSeconds(1))
        val location = Location(provider).apply {
            latitude = 23.810331234567
            longitude = 90.41251
            accuracy = metres
            time = 1_798_000_000_000
            elapsedRealtimeNanos = SystemClock.elapsedRealtimeNanos() - ageMillis * 1_000_000
            change()
        }
        service.simulateLocation(provider, location)
        settle()
    }

    private val accuracies get() = seen.filterIsInstance<PlaceState.Found>().map { it.fix.accuracy }

    private fun asked(provider: String) = service.getLocationRequests(provider)

    @Test
    fun aFixTellsAllThatTheAnswerNeeds() {
        watch()
        assertEquals(listOf<PlaceState>(PlaceState.Searching), seen)

        arrives(GPS_PROVIDER, 4.26f) { altitude = 12.34 }
        arrives(GPS_PROVIDER, 3f) { isMock = true }

        val time = Instant.ofEpochMilli(1_798_000_000_000)
        val first = Fix(23.8103312, 90.41251, altitude = 12.3, accuracy = 4.3, time, mock = false)
        assertEquals(PlaceState.Found(first), seen[1])
        assertEquals(PlaceState.Found(first.copy(altitude = null, accuracy = 3.0, mock = true)), seen[2])
    }

    @Test
    fun nothingRunsBeforeOrAfterSomebodyListens() {
        val flow = Whereabouts(context).watch()
        settle()
        assertTrue(asked(GPS_PROVIDER).isEmpty())

        val listening = scope.launch { flow.collect(seen::add) }
        settle()
        listOf(GPS_PROVIDER, FUSED_PROVIDER).forEach {
            assertEquals(LocationRequest.QUALITY_HIGH_ACCURACY, asked(it).single().quality)
        }

        listening.cancel()
        settle()
        assertTrue(asked(GPS_PROVIDER).isEmpty() && asked(FUSED_PROVIDER).isEmpty())
    }

    @Test
    fun withoutPermissionNothingIsAskedOfThePhone() {
        shadowOf(context as Application).denyPermissions(ACCESS_FINE_LOCATION, ACCESS_COARSE_LOCATION)
        watch()
        shadowOf(context).grantPermissions(ACCESS_COARSE_LOCATION)
        watch()
        assertEquals(listOf(PlaceState.NotAllowed, PlaceState.OnlyApproximate), seen)
        assertTrue(asked(GPS_PROVIDER).isEmpty())
    }

    @Test
    fun switchingLocationOffAndOnIsNoticed() {
        service.setLocationEnabled(false)
        watch()
        service.setLocationEnabled(true)
        settle()
        arrives(GPS_PROVIDER, 5f)
        service.setLocationEnabled(false)
        settle()
        assertEquals(listOf(PlaceState.SwitchedOff, PlaceState.Searching), seen.take(2))
        assertEquals(PlaceState.SwitchedOff, seen.last())
        assertTrue(asked(GPS_PROVIDER).isEmpty())
    }

    @Test
    fun aPhoneWithoutAReceiverSaysSo() {
        service.removeProvider(GPS_PROVIDER)
        service.removeProvider(FUSED_PROVIDER)
        watch()
        assertEquals(listOf<PlaceState>(PlaceState.NotPossible), seen)
    }

    @Test
    fun aPlaceRememberedFromEarlierIsNotTold() {
        ShadowSystemClock.advanceBy(Duration.ofMinutes(30))
        watch()
        arrives(FUSED_PROVIDER, 5f, ageMillis = 60_000)
        assertEquals(listOf<PlaceState>(PlaceState.Searching), seen)
        arrives(FUSED_PROVIDER, 8f, ageMillis = 1000)
        assertEquals(listOf(8.0), accuracies)
    }

    @Test
    fun thePoorerProviderDoesNotReplaceAFreshGoodFix() {
        watch()
        arrives(FUSED_PROVIDER, 40f)
        arrives(GPS_PROVIDER, 6f)
        arrives(FUSED_PROVIDER, 35f)
        arrives(GPS_PROVIDER, 7f)
        assertEquals(listOf(40.0, 6.0, 7.0), accuracies)

        ShadowSystemClock.advanceBy(Duration.ofSeconds(6))
        arrives(FUSED_PROVIDER, 30f)
        assertEquals(30.0, accuracies.last())
    }

    @Test
    fun aFixWithoutAccuracyIsToldAsSuch() {
        watch()
        arrives(GPS_PROVIDER, 5f) { removeAccuracy() }
        assertEquals(listOf(null), accuracies)
        assertFalse((seen.last() as PlaceState.Found).fix.mock)
    }
}
