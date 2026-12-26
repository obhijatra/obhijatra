// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import android.content.Context
import androidx.compose.runtime.Composable
import androidx.compose.runtime.ReadOnlyComposable
import androidx.compose.runtime.produceState
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import kotlinx.coroutines.delay

/** Tests stop the clock with this. */
internal val LocalClock = staticCompositionLocalOf<() -> Long> { System::currentTimeMillis }

/** The time in milliseconds, read again every half a minute for texts such as "3 minutes ago". */
@Composable
internal fun rememberNow(): Long {
    val clock = LocalClock.current
    return produceState(clock(), clock) {
        while (true) {
            delay(30_000)
            value = clock()
        }
    }.value
}

/** The context in the language on screen, for wording that ordinary functions put together. */
@Composable
@ReadOnlyComposable
internal fun speaker(): Context {
    // Read for its own sake: a change of language must draw the text again.
    LocalConfiguration.current
    return LocalContext.current
}
