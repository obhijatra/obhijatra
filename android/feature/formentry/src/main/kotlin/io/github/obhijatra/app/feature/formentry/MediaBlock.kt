// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.rememberTransformableState
import androidx.compose.foundation.gestures.transformable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.clipToBounds
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.paneTitle
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import io.github.obhijatra.app.core.designsystem.ButtonKind
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsIconButton
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsLoading
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsShapes
import io.github.obhijatra.app.core.designsystem.DsSpinner
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.designsystem.focusRing
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.engine.api.Media

/** The longest side at which a picture is kept in memory, by where it is shown. */
internal object PictureSide {
    const val THUMB = 240
    const val PAGE = 1080
    const val LARGE = 2160
}

/** Pictures and sound that belong to a question, a group or a note. */
@Composable
internal fun MediaBlock(gallery: Gallery, media: Media, about: String, modifier: Modifier = Modifier) {
    if (media == Media.NONE) return
    Column(modifier, verticalArrangement = Arrangement.spacedBy(DsTokens.space8)) {
        media.image?.let { FormPicture(gallery, it, media.bigImage, about) }
        media.audio?.let { SoundButton(gallery, it, about) }
        if (media.video != null) DsNotice(words(R.string.android_question_film_not_yet), tone = Tone.WARNING)
    }
}

/** A picture of the form; pressing it fills the screen. */
@Composable
private fun FormPicture(gallery: Gallery, name: String, big: String?, about: String) {
    var isLarge by remember { mutableStateOf(false) }
    val label = if (about.isBlank()) words(R.string.fill_picture) else words(R.string.fill_picture_of, "name" to about)
    when (val shown = pictureOfForm(gallery.pictures, name, PictureSide.PAGE)) {
        Shown.Loading -> Box(Modifier.fillMaxWidth().height(WAITING_HEIGHT), Alignment.Center) { DsSpinner() }

        Shown.Missing -> DsNotice(words(R.string.fill_file_missing, "name" to name), tone = Tone.WARNING)

        Shown.TooLarge -> TooLargeToShow()

        is Shown.Ready -> Image(
            shown.picture,
            label,
            Modifier
                .focusRing(DsShapes.m)
                .clip(DsShapes.m)
                .clickable(onClickLabel = words(R.string.fill_picture_larger), role = Role.Button) { isLarge = true }
                .heightIn(min = DsTokens.sizeTargetMin, max = MOST_HEIGHT)
                .widthIn(min = DsTokens.sizeTargetMin),
            contentScale = ContentScale.Fit
        )
    }
    if (isLarge) {
        LargePicture(label, { isLarge = false }) { pictureOfForm(gallery.pictures, big ?: name, PictureSide.LARGE) }
    }
}

private val MOST_HEIGHT = 320.dp
private val WAITING_HEIGHT = 160.dp

/** The whole screen for one picture, to be moved and spread with two fingers. */
@Composable
internal fun LargePicture(label: String, onClose: () -> Unit, picture: @Composable () -> Shown) {
    Dialog(onClose, DialogProperties(usePlatformDefaultWidth = false)) {
        Column(
            Modifier
                .fillMaxSize()
                .background(Ds.colours.surface)
                .safeDrawingPadding()
                .semantics { paneTitle = label }
        ) {
            Row(Modifier.fillMaxWidth().padding(DsTokens.space4), Arrangement.End) {
                DsIconButton(DsIcons.Close, words(R.string.common_close), onClose)
            }
            when (val shown = picture()) {
                Shown.Loading -> DsLoading(words(R.string.common_loading), Modifier.weight(1f))
                Shown.Missing -> DsNotice(words(R.string.common_load_failed), Modifier.padding(DsTokens.spacePage))
                Shown.TooLarge -> TooLargeToShow(Modifier.padding(DsTokens.spacePage))
                is Shown.Ready -> Spread(shown, label, Modifier.weight(1f))
            }
        }
    }
}

@Composable
private fun Spread(shown: Shown.Ready, label: String, modifier: Modifier) {
    var scale by remember { mutableFloatStateOf(1f) }
    var shift by remember { mutableStateOf(Offset.Zero) }
    val moved = rememberTransformableState { _, zoom, pan, _ ->
        scale = (scale * zoom).coerceIn(1f, 6f)
        shift = if (scale == 1f) Offset.Zero else shift + pan
    }
    Box(modifier.fillMaxWidth().clipToBounds().transformable(moved)) {
        Image(
            shown.picture,
            label,
            Modifier.fillMaxSize().graphicsLayer {
                scaleX = scale
                scaleY = scale
                translationX = shift.x
                translationY = shift.y
            },
            contentScale = ContentScale.Fit
        )
    }
}

/** Plays or stops a sound of the form. */
@Composable
internal fun SoundButton(gallery: Gallery, name: String, about: String, modifier: Modifier = Modifier) {
    val label = about.ifBlank { words(R.string.fill_sound_of_question) }
    val isPlaying = gallery.sounds.playing == "form/$name"
    DisposableEffect(name) { onDispose { if (gallery.sounds.playing == "form/$name") gallery.sounds.stop() } }
    DsButton(
        words(if (isPlaying) R.string.fill_sound_stop else R.string.fill_sound_play, "label" to label),
        { gallery.sounds.ofForm(name) },
        modifier,
        ButtonKind.TONAL,
        if (isPlaying) DsIcons.Pause else DsIcons.PlayArrow
    )
    SoundFault(gallery.sounds, "form/$name", label)
}
