// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.place

import android.location.Location
import android.os.Build
import java.time.Instant
import kotlin.math.pow
import kotlin.math.round

/** Where the phone was at one moment, rounded as in the web app: the places behind that mean nothing. */
data class Fix(
    val latitude: Double,
    val longitude: Double,
    /** Metres above the ellipsoid of the satellites' maps, not exactly above the sea; null when unknown. */
    val altitude: Double?,
    /** The true place is within this many metres two times out of three; null when unknown. */
    val accuracy: Double?,
    /** By the satellites' clock, so it is right even when the phone's is not. */
    val time: Instant,
    /** Another app made this place up. */
    val mock: Boolean
)

internal fun Location.toFix() = Fix(
    latitude = latitude.rounded(7),
    longitude = longitude.rounded(7),
    altitude = if (hasAltitude()) altitude.rounded(1) else null,
    accuracy = if (hasAccuracy()) accuracy.toDouble().rounded(1) else null,
    time = Instant.ofEpochMilli(time),
    mock = isMadeUp()
)

@Suppress("DEPRECATION")
private fun Location.isMadeUp() = if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) isMock else isFromMockProvider

private fun Double.rounded(decimals: Int): Double {
    val shift = 10.0.pow(decimals)
    return round(this * shift) / shift
}
