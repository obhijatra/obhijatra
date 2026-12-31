// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import android.content.Context
import androidx.annotation.StringRes
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.capture.files.Choice as Picked
import io.github.obhijatra.app.capture.files.FilePicker
import io.github.obhijatra.app.capture.files.FileProblem
import io.github.obhijatra.app.capture.files.rememberFilePicker
import io.github.obhijatra.app.capture.photo.PhotoCamera
import io.github.obhijatra.app.capture.picture.PictureWish
import io.github.obhijatra.app.capture.picture.UnknownPicture
import io.github.obhijatra.app.core.designsystem.ButtonKind
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsCard
import io.github.obhijatra.app.core.designsystem.DsIcon
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsShapes
import io.github.obhijatra.app.core.designsystem.DsSpinner
import io.github.obhijatra.app.core.designsystem.DsStatus
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.designsystem.focusRing
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.core.text.composed
import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.AnswerFile
import io.github.obhijatra.app.engine.api.CaptureStyle
import io.github.obhijatra.app.engine.api.FileOrigin
import io.github.obhijatra.app.engine.api.QuestionType
import java.util.Locale

private val DRAWN = setOf(CaptureStyle.DRAW, CaptureStyle.SIGNATURE)

/** Our own word: ODK forms have no way to say that a photo keeps the place where it was taken. */
private const val KEEP_PLACE = "keep-location"

internal fun FileProblem.words(context: Context, most: Long): String = when (this) {
    FileProblem.WrongKind -> context.words(R.string.fill_file_wrong_kind)
    FileProblem.Empty -> context.words(R.string.fill_file_empty)
    FileProblem.TooLarge -> context.words(R.string.fill_file_too_large, "size" to context.formats.bytes(most))
    FileProblem.TooLargeHere -> context.words(R.string.android_question_too_large_here)
    FileProblem.UnknownPicture -> context.words(R.string.fill_photo_unknown)
    FileProblem.Unreadable -> context.words(R.string.android_question_file_unreadable)
    FileProblem.NoWindow -> context.words(R.string.android_question_no_file_window)
}

/** A photo, a photo with marks on it, a drawing or a signature. */
@Composable
internal fun PictureControl(asked: Asked) {
    val question = asked.question
    val form = asked.form
    val capture = question.appearance.capture
    val file = (asked.answer as? Answer.File)?.file
    val isKeeping = form.answers.isKeeping(question.id)
    var problem by remember { mutableStateOf<FileProblem?>(null) }
    val keepsPlace = form.host.mayKeepPhotoPlace &&
        question.appearance.others.any { it.equals(KEEP_PLACE, ignoreCase = true) }
    val picker = rememberFilePicker(
        { picked ->
            when (picked) {
                is Picked.Refused -> problem = picked.problem

                is Picked.Chosen -> {
                    problem = null
                    form.answers.giveFile(question, picked.file.type, picked.file.name, picked.file::open) {
                        if (capture == CaptureStyle.ANNOTATE) form.cover = Cover.Sketch(question.id)
                    }
                }
            }
        },
        "image/*",
        PictureWish(mostPixels(question), keepsPlace),
        form.host.maxFileBytes
    )
    FaultLine(asked)
    problem?.let { DsNotice(it.words(LocalContext.current, form.host.maxFileBytes), tone = Tone.ERROR) }
    val given = words(if (capture in DRAWN) R.string.fill_drawing_given else R.string.fill_photo_given)
    if (file != null) AnswerPicture(form.gallery, file, given)
    if (isKeeping || picker.busy) return Working()
    val open = { cover: Cover ->
        form.answers.touch(question.id)
        form.cover = cover
    }
    if (capture in DRAWN) {
        val isSigned = capture == CaptureStyle.SIGNATURE
        val words = when {
            isSigned -> if (file == null) R.string.fill_sign else R.string.fill_sign_again
            else -> if (file == null) R.string.fill_draw else R.string.fill_draw_again
        }
        MainButton(words(words), DsIcons.Draw, file == null) { open(Cover.Sketch(question.id)) }
    } else {
        val take = words(if (file == null) R.string.fill_photo_take else R.string.fill_photo_again)
        MainButton(take, DsIcons.PhotoCamera, file == null) { open(Cover.Camera(question.id)) }
        if (capture == CaptureStyle.ANNOTATE && file != null) {
            DsButton(words(R.string.fill_photo_mark), { open(Cover.Sketch(question.id)) }, icon = DsIcons.Draw)
        }
        if (capture != CaptureStyle.NEW && capture != CaptureStyle.FRONT) {
            val choose = words(if (file == null) R.string.fill_photo_choose else R.string.fill_photo_other)
            DsButton(choose, { pick(asked, picker) }, icon = DsIcons.Image)
        }
    }
    if (file != null) RemoveButton(asked, if (capture in DRAWN) R.string.common_remove else R.string.fill_photo_remove)
}

private fun pick(asked: Asked, picker: FilePicker) {
    asked.form.answers.touch(asked.question.id)
    picker.choose()
}

@Composable
private fun MainButton(text: String, icon: DsIcon, isFirst: Boolean, onClick: () -> Unit) =
    DsButton(text, onClick, kind = if (isFirst) ButtonKind.TONAL else ButtonKind.OUTLINED, icon = icon, wide = isFirst)

@Composable
private fun RemoveButton(asked: Asked, @StringRes words: Int) = QuietButton(
    words(words),
    { asked.form.answers.clear(asked.question.id) },
    isDangerous = true,
    icon = DsIcons.Delete
)

@Composable
internal fun Working() = Row(
    Modifier.semantics(mergeDescendants = true) { liveRegion = LiveRegionMode.Polite },
    horizontalArrangement = Arrangement.spacedBy(DsTokens.space12),
    verticalAlignment = Alignment.CenterVertically
) {
    DsSpinner()
    Text(words(R.string.common_working), style = DsType.body)
}

private val PHOTO_HEIGHT = 320.dp

/** The photo or drawing of an answer; pressing it fills the screen. */
@Composable
internal fun AnswerPicture(gallery: Gallery, file: AnswerFile, label: String) {
    var isLarge by remember { mutableStateOf(false) }
    when (val shown = pictureOfRecord(gallery.pictures, file, PictureSide.PAGE)) {
        Shown.Loading -> Box(Modifier.fillMaxWidth().height(PHOTO_HEIGHT / 2), Alignment.Center) { DsSpinner() }

        Shown.Missing -> DsNotice(words(R.string.fill_file_not_here), tone = Tone.WARNING)

        Shown.TooLarge -> TooLargeToShow()

        is Shown.Ready -> Image(
            shown.picture,
            label,
            Modifier
                .focusRing(DsShapes.m)
                .clip(DsShapes.m)
                // A signature is black on white, and must not lie on a dark ground.
                .background(Color.White)
                .clickable(onClickLabel = words(R.string.fill_picture_larger), role = Role.Button) { isLarge = true }
                .fillMaxWidth()
                .heightIn(min = DsTokens.sizeTargetMin, max = PHOTO_HEIGHT),
            contentScale = ContentScale.Fit
        )
    }
    if (isLarge) {
        LargePicture(label, { isLarge = false }) { pictureOfRecord(gallery.pictures, file, PictureSide.LARGE) }
    }
}

/** A sound, a film or any other file, chosen from the phone. */
@Composable
internal fun FileControl(asked: Asked) {
    val question = asked.question
    val form = asked.form
    val most = form.host.maxFileBytes
    val file = (asked.answer as? Answer.File)?.file
    var problem by remember { mutableStateOf<FileProblem?>(null) }
    val accept = question.settings.accept ?: when (question.type) {
        QuestionType.AUDIO -> "audio/*"
        QuestionType.VIDEO -> "video/*"
        else -> null
    }
    val picker = rememberFilePicker(
        { picked ->
            when (picked) {
                is Picked.Refused -> problem = picked.problem

                is Picked.Chosen -> {
                    problem = null
                    form.answers.giveFile(question, picked.file.type, picked.file.name, picked.file::open)
                }
            }
        },
        accept,
        maxBytes = most
    )
    FaultLine(asked)
    problem?.let { DsNotice(it.words(LocalContext.current, most), tone = Tone.ERROR) }
    if (file != null) FileLine(form.gallery, file, question.type)
    if (form.answers.isKeeping(question.id) || picker.busy) return Working()
    val choose = words(if (file == null) R.string.fill_file_choose else R.string.fill_file_other)
    MainButton(choose, DsIcons.AttachFile, file == null) { pick(asked, picker) }
    if (file == null) {
        Example(words(R.string.fill_file_limit, "size" to formats().bytes(most)))
    } else {
        RemoveButton(asked, R.string.common_remove)
    }
}

private val ENDING = Regex("""\.(\w{2,5})$""")

/** "File: PDF · 1.2 MB". The name a file had is not kept, and the one it has in the record says nothing. */
@Composable
internal fun FileLine(gallery: Gallery, file: AnswerFile, type: QuestionType) {
    val kind = ENDING.find(file.name)?.groupValues?.get(1)?.uppercase(Locale.ROOT)
    val name = if (type == QuestionType.FILE && kind != null) {
        words(R.string.fill_file_given, "kind" to kind)
    } else {
        words(kindOf(type))
    }
    if (file.origin == FileOrigin.ELSEWHERE) {
        return DsNotice("$name. ${words(R.string.fill_file_not_here)}", tone = Tone.WARNING)
    }
    DsCard(quiet = true) {
        DsStatus("$name · ${formats().bytes(file.size)}", tone = Tone.SUCCESS, icon = DsIcons.CheckCircle)
        if (type == QuestionType.AUDIO) RecordSound(gallery, file, name)
    }
}

@Composable
private fun RecordSound(gallery: Gallery, file: AnswerFile, name: String) {
    val key = "record/${file.name}"
    val isPlaying = gallery.sounds.playing == key
    DisposableEffect(key) { onDispose { if (gallery.sounds.playing == key) gallery.sounds.stop() } }
    DsButton(
        words(if (isPlaying) R.string.fill_sound_stop else R.string.fill_sound_play, "label" to name),
        { gallery.sounds.ofRecord(file) },
        icon = if (isPlaying) DsIcons.Pause else DsIcons.PlayArrow
    )
    SoundFault(gallery.sounds, key, name)
}

/** The text of a barcode or QR code: scanned, or typed when the code is damaged. */
@Composable
internal fun CodeControl(asked: Asked) {
    val question = asked.question
    val field = asked.typed({ answer -> listOf((answer as? Answer.Text)?.text.orEmpty()) }) { (text) ->
        Reading.Read(composed(text).trim().ifEmpty { null }?.let(Answer::Text))
    }
    val isHidden = question.appearance.hidden
    if (isHidden) FaultLine(asked)
    val scan = words(if (asked.answer == null) R.string.fill_scan else R.string.fill_scan_again)
    MainButton(scan, DsIcons.QrCodeScanner, asked.answer == null) {
        asked.form.answers.touch(question.id)
        asked.form.cover = Cover.Scanner(question.id)
    }
    if (isHidden) {
        if (asked.answer != null) {
            DsStatus(words(R.string.fill_scanned), tone = Tone.SUCCESS, icon = DsIcons.CheckCircle)
        }
        return
    }
    Example(words(R.string.fill_scan_or_type))
    TypedBox(asked, field, keyboard = KeyboardOptions(autoCorrectEnabled = false))
}
