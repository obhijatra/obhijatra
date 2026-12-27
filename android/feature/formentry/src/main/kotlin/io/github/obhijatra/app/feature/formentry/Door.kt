// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.foundation.layout.Column
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.collapse
import androidx.compose.ui.semantics.expand
import androidx.compose.ui.semantics.semantics
import io.github.obhijatra.app.core.designsystem.ButtonKind
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsActionArea
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsEmpty
import io.github.obhijatra.app.core.designsystem.DsIcon
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsLoading
import io.github.obhijatra.app.core.designsystem.DsPage
import io.github.obhijatra.app.core.designsystem.DsScreen
import io.github.obhijatra.app.core.designsystem.DsTopBar
import io.github.obhijatra.app.core.designsystem.DsType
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
 * @param details for the person who manages the form, in English on every phone; see [supportDetails].
 */
@Composable
fun FormNotOpen(
    title: String,
    heading: String,
    text: String,
    ways: List<WayOn>,
    onLeave: () -> Unit,
    modifier: Modifier = Modifier,
    icon: DsIcon = DsIcons.Error,
    details: String? = null
) = DsScreen(
    // Whoever hears the app was already told [title], while the form was on its way.
    { DsTopBar(title, screen = heading, leave = Leave.BACK, onLeave = onLeave) },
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
    DsPage {
        DsEmpty(heading, text = text, icon = icon)
        details?.let { Details(it) }
    }
}

/** What the person who manages the form needs to find the mistake; whoever fills it in passes it on. */
@Composable
private fun Details(text: String) {
    var isOpen by rememberSaveable { mutableStateOf(false) }
    Column {
        QuietButton(
            words(R.string.fill_open_details),
            { isOpen = !isOpen },
            Modifier.semantics { if (isOpen) collapse { true } else expand { true } },
            trailing = if (isOpen) DsIcons.KeyboardArrowUp else DsIcons.ExpandMore
        )
        if (isOpen) Text(text, color = Ds.colours.muted, style = DsType.body)
    }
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
