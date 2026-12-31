// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.places

import androidx.activity.compose.BackHandler
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.AnimatedContentTransitionScope
import androidx.compose.animation.ContentTransform
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.SaveableStateHolder
import androidx.compose.runtime.saveable.rememberSaveableStateHolder
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.IntOffset
import io.github.obhijatra.app.core.designsystem.Ds

/**
 * Shows the place where the person is, and leads back when the phone says so. What a screen keeps with
 * `rememberSaveable`, such as how far a list was moved, is there again when the person comes back.
 *
 * @param isCovered shows nothing at all, for the moment in which nobody knows yet who is looking.
 */
@Composable
fun PlacesOnScreen(places: Places, isCovered: Boolean, screen: @Composable (Entry) -> Unit) {
    // Also collected while the app is in the background: its first picture afterwards must be the right one.
    val now by places.now.collectAsState()
    val saved = rememberSaveableStateHolder()
    ForgetLeft(saved, now.keys)
    BackHandler(now.mayGoBack && !isCovered) { places.back() }
    Box(Modifier.fillMaxSize().background(Ds.colours.surface)) {
        val entry = now.entry
        when {
            isCovered || entry == null -> {}

            // Not in the animation below, where something of what the lock hides would be seen for a moment longer.
            entry.place == Place.Lock -> saved.SaveableStateProvider(entry.key) { screen(entry) }

            else -> Moving(now, saved, screen)
        }
    }
}

@Composable
private fun Moving(now: Places.Now, saved: SaveableStateHolder, screen: @Composable (Entry) -> Unit) {
    val still = Ds.still
    val fade = Ds.fade<Float>()
    val movement = Ds.movement<IntOffset>()
    val change: AnimatedContentTransitionScope<Places.Now>.() -> ContentTransform = {
        val side = if (targetState.isForward) 1 else -1
        val come = if (still) fadeIn(fade) else fadeIn(fade) + slideInHorizontally(movement) { side * it / PART }
        come togetherWith fadeOut(fade)
    }
    // Under this key everything on the screen is kept as well, so it must be the same after a new start of the app.
    AnimatedContent(now, Modifier.fillMaxSize(), change, contentKey = { it.entry?.key }, label = "place") { shown ->
        shown.entry?.let { saved.SaveableStateProvider(it.key) { screen(it) } }
    }
}

/** A place that was left and is gone to again begins at its top. */
@Composable
private fun ForgetLeft(saved: SaveableStateHolder, keys: Set<String>) {
    var known by remember { mutableStateOf(keys) }
    LaunchedEffect(keys) {
        (known - keys).forEach(saved::removeState)
        known = keys
    }
}

/** New screens come in from a small part of the width: enough to see the direction, and little to draw. */
private const val PART = 12
