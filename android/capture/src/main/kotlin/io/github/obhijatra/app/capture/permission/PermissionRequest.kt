// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.permission

import android.Manifest
import android.app.Activity
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.provider.Settings
import androidx.activity.compose.LocalActivity
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts.RequestMultiplePermissions
import androidx.compose.runtime.Composable
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.Stable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.core.content.edit
import androidx.lifecycle.compose.LifecycleResumeEffect

/** What the app has to ask the person for. */
enum class PhonePermission(internal val names: List<String>) {
    Camera(listOf(Manifest.permission.CAMERA)),

    /** Android ignores a request for the exact place that does not name the approximate one too. */
    Place(listOf(Manifest.permission.ACCESS_FINE_LOCATION, Manifest.permission.ACCESS_COARSE_LOCATION)),

    /** The network that the phone is in. Android has it only since version 17. */
    LocalNetwork(listOf(Manifest.permission.ACCESS_LOCAL_NETWORK))
}

enum class PermissionStatus {
    Granted,

    /** The person has not been asked on this screen yet. */
    NotAsked,

    /** Only for a place: the phone tells the app roughly where it is, which is no use for an answer. */
    OnlyApproximate,

    /** Refused just now; the person may still be asked again when they want to. */
    Refused,

    /** Android does not ask any more. Only the settings of the app can change that. */
    Blocked
}

/** One permission, asked for at the moment it is needed. */
@Stable
class PermissionRequest internal constructor(private val permission: PhonePermission, private val activity: Activity) {
    private val notes = activity.getSharedPreferences("capture", Context.MODE_PRIVATE)
    private val refusedBefore = "refused_${permission.name}"
    internal var launch: (Array<String>) -> Unit = {}

    var status by mutableStateOf(whenOpened())
        private set

    /** Lets Android ask. Say why first; [PermissionGate] does. */
    fun ask() = launch(permission.names.toTypedArray())

    /** The page of the app in the phone's settings. */
    fun openSettings() {
        val page = Uri.fromParts("package", activity.packageName, null)
        activity.startActivity(Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, page))
    }

    private fun has(name: String) = activity.checkSelfPermission(name) == PackageManager.PERMISSION_GRANTED

    private fun whenOpened(): PermissionStatus = when {
        has(permission.names.first()) -> PermissionStatus.Granted
        permission.names.any(::has) -> PermissionStatus.OnlyApproximate
        else -> PermissionStatus.NotAsked
    }

    /** The person may come back from the settings. */
    internal fun lookAgain() {
        val now = whenOpened()
        val settled = status == PermissionStatus.Refused || status == PermissionStatus.Blocked
        if (now == PermissionStatus.Granted || !settled) status = now
    }

    /**
     * Android tells a final refusal only by silence: it neither gives the permission nor advises to explain it. A
     * question that was brushed aside the first time looks the same, so a first refusal never counts as final.
     */
    internal fun answered() {
        val now = whenOpened()
        val granted = now == PermissionStatus.Granted
        val mayAskAgain = activity.shouldShowRequestPermissionRationale(permission.names.first())
        status = when {
            granted -> now
            !mayAskAgain && notes.getBoolean(refusedBefore, false) -> PermissionStatus.Blocked
            now == PermissionStatus.OnlyApproximate -> now
            else -> PermissionStatus.Refused
        }
        notes.edit { putBoolean(refusedBefore, !granted) }
    }
}

@Composable
fun rememberPermissionRequest(permission: PhonePermission): PermissionRequest {
    val activity = checkNotNull(LocalActivity.current) { "permissions can only be asked for on a screen" }
    val request = remember(permission, activity) { PermissionRequest(permission, activity) }
    val launcher = rememberLauncherForActivityResult(RequestMultiplePermissions()) { request.answered() }
    SideEffect { request.launch = launcher::launch }
    LifecycleResumeEffect(request) {
        request.lookAgain()
        onPauseOrDispose {}
    }
    return request
}
