// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import io.github.obhijatra.app.capture.LocalCaptureLook
import io.github.obhijatra.app.capture.permission.PermissionGate
import io.github.obhijatra.app.capture.permission.PermissionReason
import io.github.obhijatra.app.capture.place.LocationSwitchedOff
import io.github.obhijatra.app.capture.place.PlaceState
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsSheet
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.withTimeoutOrNull

/** Exact enough for a place that nobody waits for on purpose. */
private const val ENOUGH = 20.0
private const val WAIT = 30_000L

/**
 * Some forms note where they are filled in, without a question about it. The person goes on meanwhile; only when
 * the app may not use the location, or it is switched off, is there something to decide.
 */
@Composable
internal fun PlaceWithoutAsking(state: FillState) {
    if (!state.needsPlace) return
    val context = LocalContext.current
    val phone = LocalPhone.current
    var obstacle by remember { mutableStateOf<PlaceState?>(null) }
    val goWithout = { state.putPlace(null) }
    if (obstacle == null) {
        LaunchedEffect(state) {
            when (val found = firstPlace(phone.places(context))) {
                is PlaceState.Found -> state.putPlace(pointOf(found.fix, allowsMock = false))
                PlaceState.NotAllowed, PlaceState.OnlyApproximate, PlaceState.SwitchedOff -> obstacle = found
                PlaceState.Searching, PlaceState.NotPossible -> goWithout()
            }
        }
        return
    }
    DsSheet(words(R.string.fill_place_use), goWithout) {
        CompositionLocalProvider(LocalCaptureLook provides FormCaptureLook) {
            PermissionGate(PermissionReason.RecordPlace) {
                // As soon as the way is free it is looked for again.
                if (obstacle == PlaceState.SwitchedOff) LocationSwitchedOff() else obstacle = null
            }
        }
        DsButton(words(R.string.android_place_go_without), goWithout, wide = true)
    }
}

private suspend fun firstPlace(places: Flow<PlaceState>): PlaceState {
    var best: PlaceState = PlaceState.Searching
    withTimeoutOrNull(WAIT) {
        places.first { now ->
            if (now != PlaceState.Searching) best = now
            when (now) {
                PlaceState.Searching -> false
                is PlaceState.Found -> (now.fix.accuracy ?: Double.MAX_VALUE) <= ENOUGH
                else -> true
            }
        }
    }
    return best
}
