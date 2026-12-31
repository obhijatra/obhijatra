// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem

import androidx.compose.foundation.BorderStroke
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.BasicAlertDialog
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MenuDefaults
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.SheetValue
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.material3.rememberBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.input.key.KeyEventType
import androidx.compose.ui.input.key.key
import androidx.compose.ui.input.key.onKeyEvent
import androidx.compose.ui.input.key.type
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.paneTitle
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextDecoration
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.DialogProperties
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words
import kotlinx.coroutines.launch

/**
 * More about something on the screen, or a few things to choose from, without leaving it.
 *
 * @param actions one or two buttons that stay at the foot of the sheet.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun DsSheet(
    title: String,
    onDismiss: () -> Unit,
    modifier: Modifier = Modifier,
    actions: (@Composable () -> Unit)? = null,
    content: @Composable ColumnScope.() -> Unit
) {
    val sheet = rememberBottomSheetState(SheetValue.Hidden, setOf(SheetValue.Hidden, SheetValue.Expanded))
    val scroll = rememberScrollState()
    val scope = rememberCoroutineScope()
    val close = { scope.launch { sheet.hide() }.invokeOnCompletion { onDismiss() }.let {} }
    ModalBottomSheet(
        onDismiss,
        modifier
            // Material would call every sheet "Bottom sheet".
            .semantics { paneTitle = title }
            .onKeyEvent {
                // Dialogs and menus know this key by themselves.
                (it.key == Key.Escape && it.type == KeyEventType.KeyUp).also { isEscape -> if (isEscape) close() }
            },
        sheetState = sheet,
        sheetMaxWidth = DsTokens.sizeSheetMax,
        shape = RoundedCornerShape(topStart = DsTokens.radiusXl, topEnd = DsTokens.radiusXl),
        containerColor = Ds.colours.surface,
        contentColor = Ds.colours.onSurface,
        tonalElevation = 0.dp,
        scrimColor = Ds.colours.scrim,
        dragHandle = null
    ) {
        // Inside, where the focus is that of the sheet. Outside the arrows would first go through what lies behind it.
        Column(Modifier.movedByKeys(scroll) { scroll.viewportSize }) {
            Row(
                Modifier.padding(start = DsTokens.space24, end = DsTokens.space12, top = DsTokens.space12),
                verticalAlignment = Alignment.CenterVertically
            ) {
                Text(title, Modifier.weight(1f).semantics { heading() }, style = DsType.title)
                DsIconButton(DsIcons.Close, words(R.string.common_close), close)
            }
            Column(
                Modifier
                    .weight(1f, fill = false)
                    .verticalScroll(scroll)
                    .padding(horizontal = DsTokens.space24)
                    .padding(top = DsTokens.space8, bottom = DsTokens.space24),
                verticalArrangement = Arrangement.spacedBy(DsTokens.space16),
                content = content
            )
            if (actions != null) DsActionArea(content = actions)
        }
    }
}

/**
 * Asks before something that cannot be undone, or that costs time or money. [title] is the question and [confirm]
 * says what will happen: "Delete draft".
 *
 * @param dangerous the thing is lost afterwards.
 * @param content more than words, such as a field to type in; keep it short.
 */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun DsDialog(
    title: String,
    confirm: String,
    onConfirm: () -> Unit,
    onDismiss: () -> Unit,
    modifier: Modifier = Modifier,
    text: String? = null,
    dismiss: String? = words(R.string.common_cancel),
    dangerous: Boolean = false,
    enabled: Boolean = true,
    busy: Boolean = false,
    content: (@Composable ColumnScope.() -> Unit)? = null
) {
    val colours = Ds.colours
    val scroll = rememberScrollState()
    // Android's own width for dialogs is too narrow on small phones and leaves no margin on others.
    BasicAlertDialog(
        onDismiss,
        // Otherwise a screen reader says "Dialogue" for every one of them.
        Modifier.semantics { paneTitle = title }.then(modifier),
        DialogProperties(usePlatformDefaultWidth = false)
    ) {
        Column(
            Modifier
                .movedByKeys(scroll) { scroll.viewportSize }
                .padding(DsTokens.space16)
                .widthIn(max = DsTokens.sizeDialogMax)
                .fillMaxWidth()
                .background(colours.surface, DsShapes.xl)
                .border(
                    colours.border,
                    if (colours.dark || colours.highVisibility) colours.outline else colours.surface,
                    DsShapes.xl
                )
                .padding(DsTokens.space24)
        ) {
            Column(
                Modifier.weight(1f, fill = false).verticalScroll(scroll),
                verticalArrangement = Arrangement.spacedBy(DsTokens.space12)
            ) {
                Text(title, Modifier.semantics { heading() }, style = DsType.title)
                if (text != null) Text(text, color = colours.muted, style = DsType.body)
                content?.invoke(this)
            }
            SideBySide(Modifier.fillMaxWidth().padding(top = DsTokens.space24)) {
                if (dismiss != null) DsButton(dismiss, onDismiss)
                DsButton(
                    confirm,
                    onConfirm,
                    kind = if (dangerous) ButtonKind.DANGER else ButtonKind.FILLED,
                    enabled = enabled,
                    busy = busy
                )
            }
        }
    }
}

/** Something that can be done from a [DsMenu]. */
class MenuItem(val text: String, val icon: DsIcon? = null, val dangerous: Boolean = false, val onClick: () -> Unit)

/** The button with three dots, for what few people need often. [label] says more than "More options" if it can. */
@Composable
fun DsMenu(items: List<MenuItem>, modifier: Modifier = Modifier, label: String = words(R.string.common_more_options)) {
    val colours = Ds.colours
    var open by remember { mutableStateOf(false) }
    Box(modifier) {
        DsIconButton(DsIcons.MoreVert, label, { open = true })
        DropdownMenu(
            open,
            { open = false },
            shape = DsShapes.m,
            containerColor = colours.surface,
            tonalElevation = 0.dp,
            border = BorderStroke(colours.border, colours.hairline)
        ) {
            for (item in items) {
                val ink = if (item.dangerous) colours.error else colours.onSurface
                DropdownMenuItem(
                    { Text(item.text, style = DsType.body) },
                    {
                        open = false
                        item.onClick()
                    },
                    Modifier.heightIn(min = DsTokens.sizeTargetMin),
                    leadingIcon = item.icon?.let { { DsIcon(it) } },
                    colors = MenuDefaults.itemColors(
                        textColor = ink,
                        leadingIconColor = if (item.dangerous) ink else colours.muted
                    )
                )
            }
        }
    }
}

/**
 * Says that something has happened, and offers to undo it. Show one with `state.showSnackbar(…)`; what the person
 * must know belongs into a [DsNotice], because this goes away by itself.
 */
@Composable
fun DsSnackbars(state: SnackbarHostState, modifier: Modifier = Modifier) {
    val colours = Ds.colours
    val beside = !largeText()
    SnackbarHost(state, modifier) { data ->
        FlowRow(
            Modifier
                .padding(DsTokens.space12)
                .widthIn(max = DsTokens.sizeDialogMax)
                .fillMaxWidth()
                .background(colours.inverse, DsShapes.m)
                .padding(start = DsTokens.space16, end = DsTokens.space4),
            itemVerticalAlignment = Alignment.CenterVertically,
            maxItemsInEachRow = if (beside) 2 else 1
        ) {
            Text(
                data.visuals.message,
                Modifier
                    .weight(1f)
                    .padding(end = DsTokens.space12)
                    .padding(vertical = DsTokens.space12)
                    // Material says "Alert" when this comes, and not what has happened.
                    .semantics { liveRegion = LiveRegionMode.Polite },
                color = colours.onInverse,
                style = DsType.body
            )
            data.visuals.actionLabel?.let {
                WordButton(it, data::performAction, colours.onInverse, Modifier.offset(x = if (beside) 0.dp else -SIDE))
            }
        }
    }
}
