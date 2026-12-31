// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.rememberUpdatedState
import io.github.obhijatra.app.capture.permission.PermissionStatus
import io.github.obhijatra.app.capture.permission.PhonePermission
import io.github.obhijatra.app.capture.permission.rememberPermissionRequest
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words

/**
 * Android keeps the app from the server: why it needs the person's permission, and the way to give it. [onOpened] is
 * called as soon as it is there, also when the person comes back from the settings.
 */
@Composable
internal fun NetworkNotice(onOpened: () -> Unit) {
    val request = rememberPermissionRequest(PhonePermission.LocalNetwork)
    val isOpen = request.status == PermissionStatus.Granted
    val tell by rememberUpdatedState(onOpened)
    LaunchedEffect(isOpen) { if (isOpen) tell() }
    if (isOpen) return
    val isBlocked = request.status == PermissionStatus.Blocked
    DsNotice(
        words(if (isBlocked) R.string.android_capture_network_blocked else R.string.android_capture_network_why),
        tone = Tone.WARNING,
        heading = words(R.string.android_capture_network_ask),
        action = words(if (isBlocked) R.string.android_capture_open_settings else R.string.common_continue),
        onAction = { if (isBlocked) request.openSettings() else request.ask() }
    )
}
