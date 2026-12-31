// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsFocusedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.text.BasicSecureTextField
import androidx.compose.foundation.text.BasicTextField
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.input.InputTransformation
import androidx.compose.foundation.text.input.KeyboardActionHandler
import androidx.compose.foundation.text.input.OutputTransformation
import androidx.compose.foundation.text.input.TextFieldDecorator
import androidx.compose.foundation.text.input.TextFieldLineLimits
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.foundation.text.input.TextObfuscationMode
import androidx.compose.foundation.text.input.clearText
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.autofill.ContentDataType
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.input.InputMode
import androidx.compose.ui.platform.LocalInputModeManager
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDataType
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.error
import androidx.compose.ui.semantics.hintText
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.TextStyle
import androidx.compose.ui.text.buildAnnotatedString
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.withStyle
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words

/**
 * A line or a box to write in. Its words stand above it, so that neither the keyboard nor a hand covers them.
 *
 * @param state holds the text. `remember` or `retain` it, not `rememberTextFieldState`: that one writes what people
 * type into the phone's saved state, outside the vault.
 * @param required true and false add the words "Required" and "Optional"; null adds nothing.
 * @param error what is wrong and how to put it right, a whole sentence. A screen reader says it when the box gets the
 *   focus and not by itself, so whoever holds somebody up with it sends the focus here; see [leaveToBeHeard].
 * @param limit the most characters. People may type more and are told how many are too many.
 * @param onDone what the last key of the keyboard does; it says "Done" unless [keyboard] says otherwise.
 * @param code for codes that are read out or compared letter by letter.
 * @param hideLabel the question above already says it. Screen readers still hear [label], and [error] still stands
 * above the box.
 * @param end a small button inside the box.
 */
@Composable
fun DsTextField(
    state: TextFieldState,
    label: String,
    modifier: Modifier = Modifier,
    hint: String? = null,
    error: String? = null,
    required: Boolean? = null,
    enabled: Boolean = true,
    readOnly: Boolean = false,
    lines: TextFieldLineLimits = TextFieldLineLimits.SingleLine,
    limit: Int? = null,
    keyboard: KeyboardOptions = KeyboardOptions.Default,
    onDone: (() -> Unit)? = null,
    input: InputTransformation? = null,
    output: OutputTransformation? = null,
    prefix: String? = null,
    suffix: String? = null,
    code: Boolean = false,
    hideLabel: Boolean = false,
    end: (@Composable () -> Unit)? = null
) {
    val source = remember { MutableInteractionSource() }
    val focused by source.collectIsFocusedAsState()
    BasicTextField(
        state,
        modifier.fillMaxWidth().fieldSemantics(label.takeIf { hideLabel }, error).leftByTab(),
        enabled = enabled,
        readOnly = readOnly,
        inputTransformation = input,
        textStyle = fieldText(if (code) DsType.bodyL.copy(letterSpacing = 1.5.sp) else DsType.bodyL),
        keyboardOptions = if (onDone != null && keyboard.imeAction == ImeAction.Unspecified) {
            keyboard.copy(imeAction = ImeAction.Done)
        } else {
            keyboard
        },
        onKeyboardAction = onDone?.let { KeyboardActionHandler { _ -> it() } },
        lineLimits = lines,
        interactionSource = source,
        cursorBrush = SolidColor(Ds.colours.primary),
        outputTransformation = output,
        decorator = TextFieldDecorator { text ->
            Column {
                if (!hideLabel) DsLabel(label, required = required, hint = hint)
                if (error != null) DsError(error, Modifier.padding(top = DsTokens.space4), isTold = false)
                FieldBox(
                    focused,
                    error != null,
                    enabled,
                    Modifier.padding(top = if (hideLabel && error == null) 0.dp else DsTokens.space8)
                ) {
                    if (prefix != null) Affix(prefix)
                    Box(Modifier.weight(1f).padding(vertical = DsTokens.space12)) { text() }
                    if (suffix != null) Affix(suffix)
                    end?.invoke()
                }
                if (limit != null) Counter(limit - state.text.codePoints().count().toInt(), limit)
            }
        }
    )
}

/**
 * For a password or a long PIN: what is typed is hidden, and an eye shows it.
 *
 * @param error as for [DsTextField].
 * @param digits opens the number keyboard.
 */
@Composable
fun DsSecretField(
    state: TextFieldState,
    label: String,
    modifier: Modifier = Modifier,
    hint: String? = null,
    error: String? = null,
    enabled: Boolean = true,
    digits: Boolean = false,
    action: ImeAction = ImeAction.Done,
    onDone: (() -> Unit)? = null,
    input: InputTransformation? = null
) {
    val source = remember { MutableInteractionSource() }
    val focused by source.collectIsFocusedAsState()
    var shown by remember { mutableStateOf(false) }
    BasicSecureTextField(
        state,
        modifier.fillMaxWidth().fieldSemantics(null, error),
        enabled = enabled,
        inputTransformation = input,
        textStyle = fieldText(DsType.bodyL),
        keyboardOptions = KeyboardOptions(
            autoCorrectEnabled = false,
            keyboardType = if (digits) KeyboardType.NumberPassword else KeyboardType.Password,
            imeAction = action
        ),
        onKeyboardAction = onDone?.let { KeyboardActionHandler { _ -> it() } },
        interactionSource = source,
        cursorBrush = SolidColor(Ds.colours.primary),
        textObfuscationMode = if (shown) TextObfuscationMode.Visible else TextObfuscationMode.RevealLastTyped,
        decorator = TextFieldDecorator { text ->
            Column {
                DsLabel(label, hint = hint)
                if (error != null) DsError(error, Modifier.padding(top = DsTokens.space4), isTold = false)
                FieldBox(focused, error != null, enabled, Modifier.padding(top = DsTokens.space8)) {
                    Box(Modifier.weight(1f).padding(vertical = DsTokens.space12)) { text() }
                    DsIconButton(
                        if (shown) DsIcons.VisibilityOff else DsIcons.Visibility,
                        words(if (shown) R.string.common_password_hide else R.string.common_password_show),
                        { shown = !shown }
                    )
                }
            }
        }
    )
}

/**
 * Finds something in a list below it. The [label] says what is searched, "Search people", and stands in the box
 * while that is empty. Read [state] with `snapshotFlow` and wait a moment after the last letter where a search costs
 * something.
 */
@Composable
fun DsSearchField(state: TextFieldState, label: String, modifier: Modifier = Modifier, onSearch: () -> Unit = {}) {
    val source = remember { MutableInteractionSource() }
    val focused by source.collectIsFocusedAsState()
    val box = remember { FocusRequester() }
    val mode = LocalInputModeManager.current
    BasicTextField(
        state,
        modifier.fillMaxWidth().focusRequester(box).fieldSemantics(label, null),
        textStyle = fieldText(DsType.body),
        keyboardOptions = KeyboardOptions(autoCorrectEnabled = false, imeAction = ImeAction.Search),
        onKeyboardAction = { onSearch() },
        lineLimits = TextFieldLineLimits.SingleLine,
        interactionSource = source,
        cursorBrush = SolidColor(Ds.colours.primary),
        decorator = TextFieldDecorator { text ->
            FieldBox(focused, wrong = false, enabled = true) {
                DsIcon(DsIcons.Search, Modifier.padding(end = DsTokens.space12), colour = Ds.colours.muted)
                Box(Modifier.weight(1f).padding(vertical = DsTokens.space12)) {
                    if (state.text.isEmpty()) {
                        Text(label, Modifier.clearAndSetSemantics {}, color = Ds.colours.muted, style = DsType.body)
                    }
                    text()
                }
                if (state.text.isNotEmpty()) {
                    DsIconButton(DsIcons.Close, words(R.string.common_clear), {
                        // This button goes away, and Android would send the focus to the top of the screen. Whoever
                        // touches has no focus on it to lose.
                        if (mode.inputMode == InputMode.Keyboard) box.requestFocus()
                        state.clearText()
                    })
                }
            }
        }
    )
}

/** The words above something to fill in or to choose from; [DsTextField] brings its own. */
@Composable
fun DsLabel(text: String, modifier: Modifier = Modifier, required: Boolean? = null, hint: String? = null) {
    Column(modifier) {
        Text(withNeed(text, required), style = DsType.label)
        if (hint != null) Text(hint, color = Ds.colours.muted, style = DsType.caption)
    }
}

/** [text] and "Required" or "Optional" behind it, for a label or a question; screen readers read it as one. */
@Composable
fun withNeed(text: String, required: Boolean?): AnnotatedString = buildAnnotatedString {
    append(text)
    if (required != null) {
        append("  ")
        val quiet = SpanStyle(Ds.colours.muted, DsTokens.typeCaptionSize, DsTokens.weightRegular)
        withStyle(quiet) { append(words(if (required) R.string.common_required else R.string.common_optional)) }
    }
}

/**
 * What is wrong with one answer, right above it. Screen readers say it as soon as it appears, unless [isTold] is false:
 * where the focus is sent to it, it would be heard twice.
 */
@Composable
fun DsError(text: String, modifier: Modifier = Modifier, isTold: Boolean = true) {
    val prefix = words(R.string.common_error_prefix)
    Row(
        modifier.clearAndSetSemantics {
            contentDescription = "$prefix $text"
            if (isTold) liveRegion = LiveRegionMode.Polite
        },
        horizontalArrangement = Arrangement.spacedBy(DsTokens.space8)
    ) {
        DsIcon(DsIcons.Error, Modifier.padding(top = 2.dp), size = besideText(), colour = Ds.colours.error)
        Text(text, color = Ds.colours.error, style = DsType.label)
    }
}

private fun Modifier.fieldSemantics(hiddenLabel: String?, wrong: String?): Modifier = semantics {
    // By itself every box takes part in the phone's autofill, which offers to keep what was typed: a PIN or a masked
    // answer would end up in a password manager, and with that in somebody's account.
    contentDataType = ContentDataType.None
    if (hiddenLabel != null) hintText = hiddenLabel
    if (wrong != null) error(wrong)
}

@Composable
private fun fieldText(style: TextStyle): TextStyle = style.copy(color = Ds.colours.onSurface)

@Composable
private fun FieldBox(
    focused: Boolean,
    wrong: Boolean,
    enabled: Boolean,
    modifier: Modifier = Modifier,
    content: @Composable RowScope.() -> Unit
) {
    val colours = Ds.colours
    val edge = when {
        wrong -> colours.error
        focused -> colours.focus
        else -> colours.outline
    }
    Row(
        modifier
            .fillMaxWidth()
            .heightIn(min = DsTokens.sizeInputMin)
            .background(if (enabled) colours.surface else colours.raised, DsShapes.m)
            .border(if (focused || wrong) colours.border + 1.dp else colours.border, edge, DsShapes.m)
            .padding(start = DsTokens.space16, end = DsTokens.space4)
            .alpha(if (enabled) 1f else 0.6f),
        verticalAlignment = Alignment.CenterVertically,
        content = content
    )
}

@Composable
private fun Affix(text: String) {
    Text(text, Modifier.padding(end = DsTokens.space12), color = Ds.colours.muted, style = DsType.bodyL)
}

/** Only where it matters: a number that changes with every letter is a distraction. */
@Composable
private fun Counter(left: Int, limit: Int) {
    if (left > maxOf(20, limit / 10)) return
    Text(
        if (left < 0) {
            words(R.string.common_characters_over, "n" to -left)
        } else {
            words(R.string.common_characters_left, "n" to left)
        },
        Modifier.padding(top = DsTokens.space4),
        color = if (left < 0) Ds.colours.error else Ds.colours.muted,
        style = if (left < 0) DsType.caption.copy(fontWeight = DsTokens.weightStrong) else DsType.caption
    )
}
