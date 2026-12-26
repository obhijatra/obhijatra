// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.produceState
import androidx.compose.ui.Modifier
import io.github.obhijatra.app.core.designsystem.ButtonKind
import io.github.obhijatra.app.core.designsystem.DsActionArea
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsEmpty
import io.github.obhijatra.app.core.designsystem.DsIcon
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsLoading
import io.github.obhijatra.app.core.designsystem.DsPage
import io.github.obhijatra.app.core.designsystem.DsScreen
import io.github.obhijatra.app.core.designsystem.DsTopBar
import io.github.obhijatra.app.core.designsystem.Leave
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words
import kotlinx.coroutines.delay

/** Something the person can do where a form does not open. */
class WayOn(val label: String, val isBusy: Boolean = false, val onTake: () -> Unit)

/**
 * In the place of a form or of a record: why it is not here, and what to do now.
 *
 * @param text whole sentences.
 * @param ways one or two; the last one is what most people will want.
 */
@Composable
fun FormNotOpen(
    title: String,
    heading: String,
    text: String,
    ways: List<WayOn>,
    onLeave: () -> Unit,
    modifier: Modifier = Modifier,
    icon: DsIcon = DsIcons.Error
) = DsScreen(
    { DsTopBar(title, leave = Leave.BACK, onLeave = onLeave) },
    modifier,
    actions = {
        DsActionArea {
            ways.forEachIndexed { i, way ->
                val kind = if (i == ways.lastIndex) ButtonKind.FILLED else ButtonKind.OUTLINED
                DsButton(way.label, way.onTake, kind = kind, busy = way.isBusy)
            }
        }
    }
) {
    DsPage { DsEmpty(heading, text = text, icon = icon) }
}

/** A form or a record is on its way. Most are here before anyone could see a sign of that, which would only flicker. */
@Composable
fun FormOpening(title: String, onLeave: () -> Unit, modifier: Modifier = Modifier) {
    val isSlow by produceState(false) {
        delay(300)
        value = true
    }
    DsScreen({ DsTopBar(title, leave = Leave.BACK, onLeave = onLeave) }, modifier) {
        if (isSlow) DsPage { DsLoading(words(R.string.common_loading)) }
    }
}
