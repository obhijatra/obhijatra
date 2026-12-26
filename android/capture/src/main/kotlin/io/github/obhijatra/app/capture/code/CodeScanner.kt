// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.code

import android.os.SystemClock
import android.util.Size
import androidx.camera.core.ImageAnalysis
import androidx.camera.core.resolutionselector.ResolutionSelector
import androidx.camera.core.resolutionselector.ResolutionStrategy
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.capture.LocalCaptureLook
import io.github.obhijatra.app.capture.camera.CameraOnScreen
import io.github.obhijatra.app.capture.camera.LiveCamera
import io.github.obhijatra.app.capture.permission.PermissionGate
import io.github.obhijatra.app.capture.permission.PermissionReason
import io.github.obhijatra.app.core.strings.R
import java.util.concurrent.Executors

/**
 * Reads codes with the camera, after asking for it where that is needed. [onCode] hears of each code once, for as long
 * as this is on the screen; close it and open it again to read the same code again.
 *
 * Someone who cannot or will not use the camera needs another way: [otherWay] is the place for it, for example a
 * button for typing the code. It is always there, below whatever is shown. The whole needs a limited height.
 */
@Composable
fun CodeScanner(
    onCode: (ScannedCode) -> Unit,
    modifier: Modifier = Modifier,
    kinds: Set<CodeKind> = CodeKind.entries.toSet(),
    front: Boolean = false,
    otherWay: @Composable () -> Unit = {}
) {
    PermissionGate(PermissionReason.ScanCode, modifier, otherWay) {
        val watcher = remember(kinds) { CodeWatcher({ ZxingReader(kinds) }, SystemClock::elapsedRealtime) }
        val analysis = remember { smallPictures() }
        val camera = remember { CameraOnScreen() }
        DisposableEffect(watcher) {
            val thread = Executors.newSingleThreadExecutor()
            analysis.setAnalyzer(thread, watcher)
            onDispose {
                analysis.clearAnalyzer()
                thread.shutdown()
            }
        }
        Scanning(watcher, onCode) {
            LiveCamera(analysis, camera, Modifier.weight(1f).fillMaxWidth(), front, near = true) { ScanFrame() }
        }
    }
}

@Composable
internal fun Scanning(watcher: CodeWatcher, onCode: (ScannedCode) -> Unit, camera: @Composable ColumnScope.() -> Unit) {
    var impossible by remember(watcher) { mutableStateOf(false) }
    val haptics = LocalHapticFeedback.current
    val tell by rememberUpdatedState(onCode)
    LaunchedEffect(watcher) {
        for (sighting in watcher.sightings) {
            when (sighting) {
                Sighting.Impossible -> impossible = true

                is Sighting.Read -> {
                    haptics.performHapticFeedback(HapticFeedbackType.Confirm)
                    tell(sighting.code)
                }
            }
        }
    }
    Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
        if (impossible) {
            LocalCaptureLook.current.notice(stringResource(R.string.fill_scanner_failed), Modifier)
        } else {
            camera()
            Text(
                stringResource(R.string.fill_scan_hint),
                Modifier.fillMaxWidth().padding(horizontal = 16.dp),
                style = MaterialTheme.typography.bodyMedium
            )
        }
    }
}

/** Where to hold the code. Codes outside it are read as well; the one nearest to the middle counts. */
@Composable
internal fun ScanFrame() {
    Box(Modifier.fillMaxWidth(0.7f).aspectRatio(3 / 2f).border(3.dp, Color.White, RoundedCornerShape(12.dp)))
}

/** Large enough for a dense code seen from half a metre away, small enough to be read ten times a second. */
private fun smallPictures(): ImageAnalysis {
    val size = ResolutionStrategy(Size(1280, 960), ResolutionStrategy.FALLBACK_RULE_CLOSEST_LOWER_THEN_HIGHER)
    return ImageAnalysis.Builder()
        .setResolutionSelector(ResolutionSelector.Builder().setResolutionStrategy(size).build())
        .setBackpressureStrategy(ImageAnalysis.STRATEGY_KEEP_ONLY_LATEST)
        .build()
}
