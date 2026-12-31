// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.defaultMinSize
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words

/** What something means for the person. Only ERROR asks them to act; waiting and being offline are NEUTRAL. */
enum class Tone { NEUTRAL, INFO, SUCCESS, WARNING, ERROR }

/** How each state of a record looks and is called everywhere, on the way to the office and in its review. */
enum class RecordState(internal val tone: Tone, internal val icon: DsIcon, internal val words: Int) {
    SAVED(Tone.NEUTRAL, DsIcons.Smartphone, R.string.common_state_saved),
    OFFLINE(Tone.NEUTRAL, DsIcons.CloudOff, R.string.common_state_offline),
    WAITING(Tone.NEUTRAL, DsIcons.Schedule, R.string.common_state_waiting),
    SENDING(Tone.INFO, DsIcons.Sync, R.string.common_state_sending),
    SENT(Tone.SUCCESS, DsIcons.CloudDone, R.string.common_state_sent),
    HEAD_OFFICE(Tone.SUCCESS, DsIcons.DoneAll, R.string.common_state_headoffice),
    ATTENTION(Tone.ERROR, DsIcons.Warning, R.string.common_state_attention),
    NOT_REVIEWED(Tone.NEUTRAL, DsIcons.Schedule, R.string.common_state_received),
    HAS_ISSUES(Tone.WARNING, DsIcons.Flag, R.string.common_state_has_issues),
    APPROVED(Tone.SUCCESS, DsIcons.CheckCircle, R.string.common_state_approved),
    REJECTED(Tone.ERROR, DsIcons.Block, R.string.common_state_rejected)
}

/** The state of a record, in the words that all parts of the product use unless [text] says it closer. */
@Composable
fun DsStatus(state: RecordState, modifier: Modifier = Modifier, text: String? = null, filled: Boolean = false) {
    DsStatus(text ?: words(state.words), modifier, state.tone, state.icon, filled)
}

/**
 * A short state: a sign and words, because colour alone says nothing to many people.
 *
 * @param filled on a tinted ground, for the one state at the top of a screen. In lists the plain form is calmer.
 */
@Composable
fun DsStatus(
    text: String,
    modifier: Modifier = Modifier,
    tone: Tone = Tone.NEUTRAL,
    icon: DsIcon? = null,
    filled: Boolean = false
) {
    val (ground, ink) = tone.tint()
    Row(
        modifier.then(
            if (filled) {
                Modifier.ground(ground, DsShapes.s, tone.sign()).padding(horizontal = 10.dp, vertical = 4.dp)
            } else {
                Modifier
            }
        ),
        horizontalArrangement = Arrangement.spacedBy(6.dp),
        verticalAlignment = Alignment.CenterVertically
    ) {
        if (icon != null) DsIcon(icon, size = besideText(18.dp), colour = if (filled) ink else tone.sign())
        Text(
            text,
            color = if (filled) ink else Ds.colours.onSurface,
            style = if (filled) DsType.label else DsType.label.copy(fontWeight = FontWeight.Normal)
        )
    }
}

/** A state that opens more about itself when pressed, such as how sending is going. */
@Composable
fun DsStatusButton(
    text: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    tone: Tone = Tone.NEUTRAL,
    icon: DsIcon? = null
) {
    val (ground, ink) = tone.tint()
    Row(
        modifier
            .heightIn(min = DsTokens.sizeTargetMin)
            .focusRing(DsShapes.full)
            .clip(DsShapes.full)
            .ground(ground, DsShapes.full, tone.sign())
            .pressable(role = Role.Button, onClick = onClick)
            .padding(horizontal = DsTokens.space16, vertical = DsTokens.space8),
        horizontalArrangement = Arrangement.spacedBy(DsTokens.space8),
        verticalAlignment = Alignment.CenterVertically
    ) {
        if (icon != null) DsIcon(icon, size = besideText(), colour = ink)
        Text(text, color = ink, style = DsType.label)
    }
}

/**
 * A number on an icon. [label] says what is counted; without it the number is read alone. [scale] makes up for
 * enlarged letters where there is no room for them.
 */
@Composable
internal fun DsBadge(count: Int, modifier: Modifier = Modifier, label: String? = null, scale: Float = 1f) {
    val number = formats().number(count.coerceAtMost(99)) + if (count > 99) "+" else ""
    Text(
        number,
        modifier
            .ground(Ds.colours.primary, DsShapes.full)
            .defaultMinSize(minWidth = 20.dp)
            .padding(horizontal = 5.dp)
            .semantics { if (label != null) contentDescription = label },
        color = Ds.colours.onPrimary,
        textAlign = TextAlign.Center,
        maxLines = 1,
        style = DsType.caption.copy(
            fontSize = DsType.caption.fontSize * scale,
            fontWeight = DsTokens.weightStrong,
            lineHeight = DsType.caption.fontSize * scale * 1.43f
        )
    )
}

/** The ground and the text of a tinted area. */
@Composable
internal fun Tone.tint(): Pair<Color, Color> = with(Ds.colours) {
    when (this@tint) {
        Tone.NEUTRAL -> tintNeutral to onTintNeutral
        Tone.INFO -> tintInfo to onTintInfo
        Tone.SUCCESS -> tintSuccess to onTintSuccess
        Tone.WARNING -> tintWarning to onTintWarning
        Tone.ERROR -> tintError to onTintError
    }
}

/** The colour of a sign on the plain ground. */
@Composable
internal fun Tone.sign(): Color = with(Ds.colours) {
    when (this@sign) {
        Tone.NEUTRAL -> muted
        Tone.INFO -> primary
        Tone.SUCCESS -> success
        Tone.WARNING -> warning
        Tone.ERROR -> error
    }
}
