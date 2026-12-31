// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import android.content.Context
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Modifier
import io.github.obhijatra.app.capture.CameraControl
import io.github.obhijatra.app.capture.CaptureLook
import io.github.obhijatra.app.capture.CapturedFile
import io.github.obhijatra.app.capture.LocalCaptureLook
import io.github.obhijatra.app.capture.code.CodeScanner
import io.github.obhijatra.app.capture.photo.PhotoCamera
import io.github.obhijatra.app.capture.picture.PictureWish
import io.github.obhijatra.app.capture.place.PlaceState
import io.github.obhijatra.app.capture.place.Whereabouts
import io.github.obhijatra.app.core.designsystem.ButtonKind
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsIconButton
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsScreen
import io.github.obhijatra.app.core.designsystem.DsShapes
import io.github.obhijatra.app.core.designsystem.DsTopBar
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.Leave
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.core.text.composed
import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.CaptureStyle
import io.github.obhijatra.app.engine.api.QuestionNode
import kotlinx.coroutines.flow.Flow

/**
 * What the controls use of the phone. Tests, also those of the whole app, put something else in its place, as they
 * have no camera.
 */
class Phone(
    val places: (Context) -> Flow<PlaceState> = { Whereabouts(it).watch() },
    val camera: @Composable (front: Boolean, maxPixels: Int?, onPhoto: (CapturedFile) -> Unit) -> Unit =
        { front, maxPixels, onPhoto -> PhotoCamera(onPhoto, Modifier.fillMaxSize(), maxPixels, front) },
    val scanner: @Composable (front: Boolean, onCode: (String) -> Unit) -> Unit =
        { front, onCode -> CodeScanner({ onCode(it.text) }, Modifier.fillMaxSize(), front = front) }
)

val LocalPhone = staticCompositionLocalOf { Phone() }

/** The screens of the camera and the questions for a permission, in the parts of the design system. */
internal val FormCaptureLook = CaptureLook(
    mainButton = { text, onClick, modifier, enabled ->
        DsButton(text, onClick, modifier, ButtonKind.FILLED, enabled = enabled)
    },
    otherButton = { text, onClick, modifier -> DsButton(text, onClick, modifier) },
    cameraButton = { control, label, on, onClick ->
        val icon = when (control) {
            CameraControl.Light -> DsIcons.FlashOn
            CameraControl.OtherCamera -> DsIcons.Sync
        }
        Box(Modifier.background(Ds.colours.surface, DsShapes.full)) {
            DsIconButton(icon, label, onClick, chosen = on.takeIf { control == CameraControl.Light })
        }
    },
    notice = { text, modifier -> DsNotice(text, modifier, Tone.WARNING) }
)

/** The camera over the whole screen, until a photo has been taken. */
@Composable
internal fun CameraCover(asked: Asked, onClose: () -> Unit) {
    val question = asked.question
    val title = words(R.string.fill_photo_take)
    CaptureCover(title, onClose) {
        LocalPhone.current.camera(question.appearance.capture == CaptureStyle.FRONT, mostPixels(question)) { photo ->
            val isMarked = question.appearance.capture == CaptureStyle.ANNOTATE
            asked.form.answers.giveFile(question, photo.type, photo.name, photo::open) {
                if (isMarked) asked.form.cover = Cover.Sketch(question.id)
            }
            onClose()
        }
    }
}

/** The camera over the whole screen, until it has read a code. */
@Composable
internal fun ScannerCover(asked: Asked, onClose: () -> Unit) {
    CaptureCover(words(R.string.fill_scan), onClose) {
        Column(Modifier.fillMaxSize().padding(DsTokens.spacePage), Arrangement.spacedBy(DsTokens.space12)) {
            Text(words(R.string.fill_scan_hint), style = DsType.body)
            Box(Modifier.weight(1f)) {
                LocalPhone.current.scanner(asked.question.appearance.capture == CaptureStyle.FRONT) { code ->
                    composed(code).trim().ifEmpty { null }?.let { asked.give(Answer.Text(it), isNews = true) }
                    onClose()
                }
            }
            DsButton(words(R.string.fill_scan_type), onClose, wide = true)
        }
    }
}

@Composable
private fun CaptureCover(title: String, onClose: () -> Unit, content: @Composable () -> Unit) {
    BackHandler(onBack = onClose)
    DsScreen({ DsTopBar(title, leave = Leave.CLOSE, onLeave = onClose) }) {
        CompositionLocalProvider(LocalCaptureLook provides FormCaptureLook, content = content)
    }
}

internal fun mostPixels(question: QuestionNode): Int =
    question.settings.maxPixels?.toInt()?.takeIf { it > 0 } ?: PictureWish.USUAL_LONGEST_SIDE
