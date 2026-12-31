// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import android.app.UiModeManager
import android.content.Context
import android.os.Build
import io.github.obhijatra.app.core.designsystem.Appearance
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/** How the app looks on this phone, for everyone who uses it. The lock screen needs it, so no store holds it. */
class Look(private val context: Context) {
    private val chosen = MutableStateFlow(Appearance.kept(context))
    val now: StateFlow<Appearance> = chosen.asStateFlow()

    fun choose(next: Appearance) {
        val before = chosen.value
        Appearance.keep(context, next)
        chosen.value = next
        if (next.dark != before.dark) tellAndroid(next.dark)
    }

    /**
     * Android draws the first picture of a starting app by itself. From Android 12 on it can be told to do that in the
     * dark; before, it follows the phone, whatever the person has chosen here.
     */
    private fun tellAndroid(dark: Boolean?) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.S) return
        val mode = when (dark) {
            true -> UiModeManager.MODE_NIGHT_YES
            false -> UiModeManager.MODE_NIGHT_NO
            null -> UiModeManager.MODE_NIGHT_AUTO
        }
        context.getSystemService(UiModeManager::class.java).setApplicationNightMode(mode)
    }
}
