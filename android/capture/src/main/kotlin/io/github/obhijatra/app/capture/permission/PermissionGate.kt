// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.permission

import android.os.Build
import androidx.annotation.StringRes
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.paneTitle
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.capture.LocalCaptureLook
import io.github.obhijatra.app.core.strings.R

/** What a permission is needed for; the person reads it before Android asks. */
enum class PermissionReason(
    val permission: PhonePermission,
    @param:StringRes internal val title: Int,
    @param:StringRes internal val why: Int
) {
    ScanCode(PhonePermission.Camera, R.string.android_capture_scan_ask, R.string.android_capture_scan_why),
    TakePhoto(PhonePermission.Camera, R.string.android_capture_photo_ask, R.string.android_capture_photo_why),
    RecordPlace(PhonePermission.Place, R.string.android_capture_place_ask, R.string.android_capture_place_why),

    /** Only after a failure of which the phone says that this is the reason. */
    ReachServer(
        PhonePermission.LocalNetwork,
        R.string.android_capture_network_ask,
        R.string.android_capture_network_why
    )
}

/**
 * Shows [content] once the permission is there. Until then it says why it is needed, lets Android ask when the person
 * agrees, and shows the way to the settings after a final refusal. [otherWay] is always there: whoever says no must
 * still be able to answer, for example by typing.
 *
 * It can fill a screen or stand in a page that scrolls.
 */
@Composable
fun PermissionGate(
    reason: PermissionReason,
    modifier: Modifier = Modifier,
    otherWay: @Composable () -> Unit = {},
    content: @Composable () -> Unit
) {
    val request = rememberPermissionRequest(reason.permission)
    BoxWithConstraints(modifier) {
        val limited = constraints.hasBoundedHeight
        Column(verticalArrangement = Arrangement.spacedBy(12.dp)) {
            // The buttons keep their room; what does not fit above them scrolls.
            Box(if (limited) Modifier.weight(1f, fill = false) else Modifier) {
                if (request.status == PermissionStatus.Granted) {
                    content()
                } else {
                    val scroll = if (limited) Modifier.verticalScroll(rememberScrollState()) else Modifier
                    Explanation(reason, request.status, scroll)
                }
            }
            if (request.status != PermissionStatus.Granted) Agreeing(request)
            otherWay()
        }
    }
}

@Composable
private fun Explanation(reason: PermissionReason, status: PermissionStatus, modifier: Modifier) {
    val title = stringResource(reason.title)
    // It takes the place of the button that was pressed. A screen reader says the name of a part that comes.
    Column(modifier.semantics { paneTitle = title }, Arrangement.spacedBy(16.dp)) {
        Text(
            title,
            Modifier.semantics { heading() },
            style = MaterialTheme.typography.headlineSmall
        )
        problemOf(reason.permission, status)?.let { LocalCaptureLook.current.notice(stringResource(it), Modifier) }
        if (status != PermissionStatus.Blocked) {
            Text(stringResource(reason.why), style = MaterialTheme.typography.bodyLarge)
            // Since Android 12 the person can choose to tell only roughly where they are.
            if (reason.permission == PhonePermission.Place && Build.VERSION.SDK_INT >= Build.VERSION_CODES.S) {
                Text(stringResource(R.string.android_capture_place_precise), style = MaterialTheme.typography.bodyLarge)
            }
        }
    }
}

@Composable
private fun Agreeing(request: PermissionRequest) {
    val blocked = request.status == PermissionStatus.Blocked
    LocalCaptureLook.current.mainButton(
        stringResource(if (blocked) R.string.android_capture_open_settings else R.string.common_continue),
        if (blocked) request::openSettings else request::ask,
        Modifier.fillMaxWidth(),
        true
    )
}

@StringRes
private fun problemOf(permission: PhonePermission, status: PermissionStatus): Int? = when (status) {
    PermissionStatus.Refused -> when (permission) {
        PhonePermission.Camera -> R.string.android_capture_camera_refused
        PhonePermission.Place -> R.string.android_capture_place_refused
        PhonePermission.LocalNetwork -> R.string.android_capture_network_refused
    }

    PermissionStatus.Blocked -> when (permission) {
        PhonePermission.Camera -> R.string.android_capture_camera_blocked
        PhonePermission.Place -> R.string.android_capture_place_blocked
        PhonePermission.LocalNetwork -> R.string.android_capture_network_blocked
    }

    PermissionStatus.OnlyApproximate -> R.string.android_capture_place_approximate

    PermissionStatus.NotAsked, PermissionStatus.Granted -> null
}
