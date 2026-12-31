// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.drag
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.capture.TooLargeHere
import io.github.obhijatra.app.capture.ifItFits
import io.github.obhijatra.app.core.designsystem.ButtonKind
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsActionArea
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsIconButton
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsLabel
import io.github.obhijatra.app.core.designsystem.DsLoading
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsPage
import io.github.obhijatra.app.core.designsystem.DsScreen
import io.github.obhijatra.app.core.designsystem.DsShapes
import io.github.obhijatra.app.core.designsystem.DsTextField
import io.github.obhijatra.app.core.designsystem.DsTopBar
import io.github.obhijatra.app.core.designsystem.Leave
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.designsystem.focusRing
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.CaptureStyle
import kotlin.math.roundToInt
import kotlinx.coroutines.launch

/** A white sheet or a photo to draw on, over the whole screen. */
@Composable
internal fun SketchCover(asked: Asked, sheet: Sheet, onClose: () -> Unit) {
    val capture = asked.question.appearance.capture
    val isSignature = capture == CaptureStyle.SIGNATURE
    val photo = (asked.answer as? Answer.File)?.file?.takeIf { capture == CaptureStyle.ANNOTATE }
    val under = photo?.let { pictureOfRecord(asked.form.gallery.pictures, it, mostPixels(asked.question)) }
    val title = when {
        isSignature -> R.string.fill_sign
        photo != null -> R.string.fill_photo_mark
        else -> R.string.fill_draw
    }
    val ink = sheet.ink ?: if (photo != null) Ink.RED else Ink.BLACK
    var isSaving by remember { mutableStateOf(false) }
    var hasFailed by remember { mutableStateOf(false) }
    val scope = rememberCoroutineScope()
    BackHandler(onBack = onClose)
    DsScreen(
        {
            DsTopBar(words(title), leave = Leave.CLOSE, onLeave = onClose, actions = {
                DsIconButton(
                    DsIcons.Undo,
                    words(R.string.fill_stroke_undo),
                    sheet::undo,
                    enabled = sheet.lines.isNotEmpty()
                )
            })
        },
        actions = {
            DsActionArea {
                DsButton(words(R.string.fill_sheet_clear), sheet::clear, enabled = !sheet.isEmpty)
                DsButton(
                    words(R.string.common_done),
                    {
                        isSaving = true
                        hasFailed = false
                        scope.launch {
                            val paper = if (isSignature) Sheet.SIGNATURE else Sheet.DRAWING
                            val bytes = try {
                                ifItFits { sheet.picture((under as? Shown.Ready)?.picture, paper) }
                            } catch (_: TooLargeHere) {
                                hasFailed = true
                                isSaving = false
                                return@launch
                            }
                            val type = if (photo == null) "image/png" else "image/jpeg"
                            asked.form.answers.giveFile(asked.question, type, null, bytes::inputStream)
                            onClose()
                        }
                    },
                    kind = ButtonKind.FILLED,
                    enabled = !sheet.isEmpty && (photo == null || under is Shown.Ready),
                    busy = isSaving
                )
            }
        }
    ) {
        DsPage {
            if (hasFailed) DsNotice(words(R.string.fill_finish_failed), tone = Tone.ERROR)
            val here = words(if (isSignature) R.string.fill_sign_here else R.string.fill_draw_here)
            // The sheet below is called the same.
            Example(here, Modifier.clearAndSetSemantics { })
            when (under) {
                null -> {
                    val paper = if (isSignature) Sheet.SIGNATURE else Sheet.DRAWING
                    Paper(sheet, ink, null, paper.width.toFloat() / paper.height, here)
                }

                is Shown.Ready ->
                    Paper(sheet, ink, under.picture, under.picture.width.toFloat() / under.picture.height, here)

                Shown.Loading -> DsLoading(words(R.string.common_loading))

                Shown.Missing -> DsNotice(words(R.string.fill_photo_failed), tone = Tone.ERROR)

                Shown.TooLarge -> TooLargeToShow()
            }
            if (isSignature) {
                DsTextField(
                    sheet.name,
                    words(R.string.fill_sign_typed),
                    keyboard = KeyboardOptions(KeyboardCapitalization.Words, autoCorrectEnabled = false)
                )
            } else {
                Inks(ink) { sheet.ink = it }
            }
        }
    }
}

@Composable
private fun Paper(sheet: Sheet, ink: Ink, under: ImageBitmap?, shape: Float, here: String) {
    val current by rememberUpdatedState(ink)
    Canvas(
        Modifier
            .fillMaxWidth()
            .aspectRatio(shape)
            .clip(DsShapes.s)
            .background(Color.White)
            .border(Ds.colours.border, Ds.colours.outline, DsShapes.s)
            .semantics { contentDescription = here }
            .pointerInput(sheet) {
                fun share(at: Offset) =
                    Offset((at.x / size.width).coerceIn(0f, 1f), (at.y / size.height).coerceIn(0f, 1f))
                awaitEachGesture {
                    val down = awaitFirstDown()
                    // Drawing goes before scrolling: the page around the sheet can still be moved.
                    down.consume()
                    val line = Line(current)
                    line.points += share(down.position)
                    sheet.lines += line
                    drag(down.id) { change ->
                        change.historical.forEach { line.points += share(it.position) }
                        line.points += share(change.position)
                        change.consume()
                    }
                }
            }
    ) {
        under?.let { drawImage(it, dstSize = IntSize(size.width.roundToInt(), size.height.roundToInt())) }
        val stroke = Stroke(size.width * Sheet.THICKNESS, cap = StrokeCap.Round, join = StrokeJoin.Round)
        sheet.lines.forEach { drawPath(it.path(size), it.ink.colour, style = stroke) }
    }
}

@Composable
private fun Inks(chosen: Ink, onChoose: (Ink) -> Unit) = Column(
    verticalArrangement = Arrangement.spacedBy(DsTokens.space8)
) {
    DsLabel(words(R.string.fill_ink))
    FlowRow(Modifier.selectableGroup(), Arrangement.spacedBy(DsTokens.space8)) {
        for (ink in Ink.entries) {
            val name = words(ink.words)
            Box(
                Modifier
                    .size(DsTokens.sizeTargetMin)
                    .focusRing(DsShapes.full)
                    .clip(DsShapes.full)
                    .selectable(ink == chosen, role = Role.RadioButton) { onChoose(ink) }
                    .semantics { contentDescription = name }
                    .border(
                        if (ink == chosen) 3.dp else 1.dp,
                        if (ink == chosen) Ds.colours.primary else Ds.colours.outline,
                        DsShapes.full
                    )
                    .padding(DsTokens.space8)
                    .background(ink.colour, DsShapes.full)
            )
        }
    }
}
