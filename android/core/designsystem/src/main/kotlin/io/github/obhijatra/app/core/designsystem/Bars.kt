// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.WindowInsetsSides
import androidx.compose.foundation.layout.displayCutout
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.only
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.union
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.text.BasicText
import androidx.compose.foundation.text.TextAutoSize
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.paneTitle
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words

/** How a screen is left: BACK to where one came from, or CLOSE where leaving ends something, such as a form. */
enum class Leave(internal val icon: DsIcon, internal val words: Int) {
    BACK(DsIcons.ArrowBack, R.string.common_back),
    CLOSE(DsIcons.Close, R.string.common_close)
}

/** True while content has moved under the top bar; [DsScreen] says so. */
internal val LocalLifted = staticCompositionLocalOf { false }

/**
 * The bar at the top of a screen. [title] is the heading of the screen.
 *
 * @param screen what a screen reader says when the screen comes, or when this changes. It has to be told: for Android
 * the whole app is one window, in which only something has changed. Give the heading of the page here where [title]
 * says something else.
 * @param leaveLabel what the cross does when it does more than close: "Save and close".
 * @param actions two [DsIconButton]s at most.
 * @param status a second line, for the state of sending.
 */
@Composable
fun DsTopBar(
    title: String,
    modifier: Modifier = Modifier,
    subtitle: String? = null,
    screen: String = title,
    leave: Leave? = null,
    leaveLabel: String? = null,
    onLeave: () -> Unit = {},
    actions: @Composable RowScope.() -> Unit = {},
    status: (@Composable () -> Unit)? = null
) {
    val lifted = LocalLifted.current
    val insets =
        WindowInsets.statusBars.union(
            WindowInsets.displayCutout.only(WindowInsetsSides.Horizontal + WindowInsetsSides.Top)
        )
    Column(
        modifier
            .fillMaxWidth()
            .background(if (lifted) Ds.colours.bar else Ds.colours.surface)
            .semantics { paneTitle = screen }
    ) {
        Row(
            Modifier
                .windowInsetsPadding(insets)
                .fillMaxWidth()
                .heightIn(min = DsTokens.sizeBar)
                .padding(start = if (leave == null) DsTokens.spacePage else DsTokens.space4, end = DsTokens.space4),
            verticalAlignment = Alignment.CenterVertically
        ) {
            if (leave != null) DsIconButton(leave.icon, leaveLabel ?: words(leave.words), onLeave)
            Column(
                Modifier
                    .weight(1f)
                    .padding(horizontal = if (leave == null) 0.dp else DsTokens.space8, vertical = DsTokens.space8)
            ) {
                Text(
                    title,
                    Modifier.semantics { heading() },
                    maxLines = if (largeText()) 4 else 2,
                    overflow = TextOverflow.Ellipsis,
                    style = DsType.title
                )
                if (subtitle != null) Text(subtitle, color = Ds.colours.muted, style = DsType.caption)
            }
            actions()
        }
        if (status != null) {
            Box(Modifier.padding(start = DsTokens.spacePage, end = DsTokens.spacePage, bottom = DsTokens.space12)) {
                status()
            }
        }
        if (lifted) DsDivider()
    }
}

/**
 * One of the places at the foot of the first screen.
 *
 * @property countLabel what [count] counts, for screen readers: "3 records not sent yet".
 */
data class Place(val label: String, val icon: DsIcon, val count: Int = 0, val countLabel: String? = null)

/** Three to five places beside each other. The chosen one is marked by its ground, its filled sign and its weight. */
@Composable
fun DsBottomBar(places: List<Place>, chosen: Int, onChoose: (Int) -> Unit, modifier: Modifier = Modifier) {
    Column(modifier.fillMaxWidth().background(Ds.colours.bar)) {
        DsDivider()
        Row(
            Modifier
                .windowInsetsPadding(WindowInsets.navigationBars)
                .fillMaxWidth()
                .selectableGroup(),
            horizontalArrangement = Arrangement.Center
        ) {
            places.forEachIndexed { i, place -> PlaceItem(place, i == chosen, { onChoose(i) }, Modifier.weight(1f)) }
        }
    }
}

@Composable
private fun PlaceItem(place: Place, chosen: Boolean, onChoose: () -> Unit, modifier: Modifier) {
    val colours = Ds.colours
    // The bar keeps its size when letters are made larger: the places must still fit side by side.
    val fixed = 1.2f / LocalDensity.current.fontScale.coerceAtLeast(1.2f)
    Column(
        modifier
            .focusRing(DsShapes.m, inside = true)
            .selectable(chosen, role = Role.Tab, onClick = onChoose)
            .heightIn(min = 72.dp)
            .padding(horizontal = 2.dp, vertical = DsTokens.space8),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.Center
    ) {
        Box(contentAlignment = Alignment.Center) {
            val ground = if (chosen) Modifier.ground(colours.selected, DsShapes.full, colours.primary) else Modifier
            Box(Modifier.size(width = 60.dp, height = 30.dp).then(ground), contentAlignment = Alignment.Center) {
                DsIcon(place.icon, filled = chosen, colour = if (chosen) colours.onSelected else colours.muted)
            }
            if (place.count > 0) DsBadge(place.count, Modifier.offset(x = 14.dp, y = -9.dp), place.countLabel, fixed)
        }
        val most = DsTokens.typeCaptionSize * fixed
        BasicText(
            place.label,
            Modifier.padding(top = 2.dp),
            maxLines = 1,
            autoSize = TextAutoSize.StepBased(minFontSize = most * 0.7f, maxFontSize = most, stepSize = 0.5.sp),
            style = DsType.caption.copy(
                color = if (chosen) colours.onSurface else colours.muted,
                fontWeight = if (chosen) DsTokens.weightStrong else DsTokens.weightRegular,
                textAlign = TextAlign.Center
            )
        )
    }
}
