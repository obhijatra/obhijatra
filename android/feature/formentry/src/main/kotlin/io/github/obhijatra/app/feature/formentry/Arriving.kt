// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.ime
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalFocusManager
import io.github.obhijatra.app.core.designsystem.isReadOut
import io.github.obhijatra.app.core.designsystem.leaveToBeHeardAgain
import io.github.obhijatra.app.core.strings.words

/**
 * After each move the focus goes to where the person reads on, once: not again when the phone is turned.
 *
 * @param placeOf which line of the screen it is.
 */
@Composable
internal fun Arriving(form: FillState, view: View, placeOf: (At) -> Int) {
    val arrival = form.arrival
    val find by rememberUpdatedState(placeOf)
    val context = LocalContext.current
    val keyboard = WindowInsets.ime
    val density = LocalDensity.current
    val focus = LocalFocusManager.current
    LaunchedEffect(arrival, view.key) {
        if (arrival.isHandled || form.view.key != view.key) return@LaunchedEffect
        val wasTyping = keyboard.getBottom(density) > 0 && !isReadOut(context)
        arrival.isHandled = true
        view.list.show(find(arrival.at))
        val focuses = view.focuses
        val typed = form.view.page?.questions?.singleOrNull()?.takeIf { it.isTyped && arrival.at == At.Top }
        val aims = when (val at = arrival.at) {
            // Whoever types from question to question keeps the keyboard; a screen reader begins with the words.
            At.Top -> listOfNotNull(typed?.takeIf { wasTyping }?.let { focuses.answer(it.id) }, focuses.top)

            At.Problems -> listOf(focuses.problems, focuses.top)

            is At.Question -> listOf(focuses.words(at.id), focuses.top)

            is At.Fault -> listOf(focuses.answer(at.id), focuses.words(at.id), focuses.top)
        }
        if (arrival.at is At.Fault || arrival.at == At.Problems) focus.leaveToBeHeardAgain(context)
        for (aim in aims) if (focuses.send(aim)) break
    }
}

/** Only moves what cannot be seen. */
private suspend fun LazyListState.show(index: Int) {
    if (index < 0) return
    if (index == 0) return scrollToItem(0)
    val shown = layoutInfo.visibleItemsInfo.find { it.index == index }
    if (shown == null || shown.offset < 0) scrollToItem(index)
}
