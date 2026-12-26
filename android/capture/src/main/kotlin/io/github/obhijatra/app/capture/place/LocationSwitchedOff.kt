// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.place

import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.provider.Settings
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.capture.LocalCaptureLook
import io.github.obhijatra.app.core.strings.R

/** Says that location is off for the whole phone, with the way to switch it on. For [PlaceState.SwitchedOff]. */
@Composable
fun LocationSwitchedOff(modifier: Modifier = Modifier) {
    val look = LocalCaptureLook.current
    val context = LocalContext.current
    Column(modifier, Arrangement.spacedBy(12.dp)) {
        look.notice(stringResource(R.string.android_capture_place_off), Modifier)
        look.mainButton(
            stringResource(R.string.android_capture_place_switch_on),
            context::openLocationSettings,
            Modifier.fillMaxWidth(),
            true
        )
    }
}

private fun Context.openLocationSettings() {
    try {
        startActivity(Intent(Settings.ACTION_LOCATION_SOURCE_SETTINGS))
    } catch (_: ActivityNotFoundException) {
        startActivity(Intent(Settings.ACTION_SETTINGS))
    }
}
