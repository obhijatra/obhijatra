// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.collapse
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.expand
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsSaid
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.designsystem.withNeed
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.FileOrigin
import io.github.obhijatra.app.engine.api.FormNode
import io.github.obhijatra.app.engine.api.Media
import io.github.obhijatra.app.engine.api.NoteNode
import io.github.obhijatra.app.engine.api.QuestionNode
import io.github.obhijatra.app.engine.api.QuestionType
import io.github.obhijatra.app.engine.api.Text as Wording
import kotlin.math.roundToInt

/**
 * A question or a note: its words, then what is wrong, then the control, always in that order, so that the error
 * is read before the answer and is not hidden by the keyboard.
 */
@Composable
internal fun QuestionBox(asked: Asked, modifier: Modifier = Modifier) {
    val question = asked.question
    val top = asked.focuses.wordsOf(question, asked.isAlone)
    Box(modifier.fillMaxWidth().keepsFocus(asked.focuses, top)) {
        Column(Modifier.fillMaxWidth(), Arrangement.spacedBy(DsTokens.space12)) {
            QuestionWords(
                asked.form,
                question,
                question.hint,
                question.guidance,
                mediaOf(question),
                asked.focuses,
                asked.isAlone,
                isRequired = question.isRequired && !question.isReadOnly
            )
            if (question.isReadOnly) AnswerView(asked.form.gallery, question) else Control(asked)
        }
        if (question.type in COMING) AnswerThatCame(asked, Modifier.align(Alignment.BottomEnd))
    }
}

/** Their answer comes by a button or after a wait, or is read from what was typed. */
private val COMING = setOf(
    QuestionType.DATE,
    QuestionType.TIME,
    QuestionType.DATETIME,
    QuestionType.GEOPOINT,
    QuestionType.IMAGE,
    QuestionType.AUDIO,
    QuestionType.VIDEO,
    QuestionType.FILE
)

/** Says an answer that has just come, for those who do not see it appear next to the button that they pressed. */
@Composable
private fun AnswerThatCame(asked: Asked, modifier: Modifier) {
    val answer = asked.answer
    val before = remember { answer }
    var isNew by remember { mutableStateOf(false) }
    LaunchedEffect(answer) { if (answer != before) isNew = true }
    val said = when {
        !isNew || answer == null -> ""

        answer is Answer.Place -> listOfNotNull(
            words(R.string.fill_place_recorded),
            answer.point.accuracy?.takeIf { it > 0 }?.let { words(R.string.fill_accuracy, "n" to it.roundToInt()) }
        ).joinToString()

        else -> LocalContext.current.said(asked.question, answer)
    }
    DsSaid(said, modifier)
}

/** The picture that is pressed to choose needs its own way to be shown. */
private fun mediaOf(question: QuestionNode): Media {
    val isDrawing = question.media.image?.endsWith(".svg", ignoreCase = true) == true
    return if (question.appearance.imageMap && isDrawing) question.media.copy(image = null) else question.media
}

@Composable
internal fun NoteBox(
    form: FillState,
    note: NoteNode,
    focuses: Focuses,
    isAlone: Boolean,
    modifier: Modifier = Modifier
) {
    Column(modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(DsTokens.space12)) {
        QuestionWords(form, note, note.hint, note.guidance, note.media, focuses, isAlone, isRequired = false)
        note.value?.ifBlank { null }?.let {
            Text(LocalContext.current.workedOut(it), style = DsType.bodyL.copy(fontWeight = DsTokens.weightStrong))
        }
    }
}

/** On a page of its own they are also the top of the page. */
private fun Focuses.wordsOf(node: FormNode, isAlone: Boolean) = if (isAlone) top else words(node.id)

@Composable
private fun QuestionWords(
    form: FillState,
    node: FormNode,
    hint: Wording?,
    guidance: Wording?,
    media: Media,
    focuses: Focuses,
    isAlone: Boolean,
    isRequired: Boolean
) {
    val to = focuses.wordsOf(node, isAlone)
    val label = node.label?.takeIf { it.said() != null }
    val readable = Modifier.readable(focuses, to).semantics { if (isAlone) heading() }
    if (label != null) {
        val need = if (isRequired) withNeed("", required = true) else null
        FormWords(label, readable, if (isAlone) DsType.title else DsType.titleS, end = need)
    } else {
        val none = words(R.string.fill_no_label)
        Box(readable.size(1.dp).semantics { contentDescription = none })
        if (isRequired) Text(withNeed("", required = true), style = DsType.body)
    }
    MediaBlock(form.gallery, media, label?.plain.orEmpty())
    hint?.takeIf { it.said() != null }?.let { FormWords(it, colour = Ds.colours.muted) }
    guidance?.takeIf { it.said() != null }?.let { Guidance(it) }
}

/** More for the person who asks the question; most of the time nobody needs it. */
@Composable
private fun Guidance(text: Wording) {
    var isOpen by rememberSaveable { mutableStateOf(false) }
    Column {
        QuietButton(
            words(R.string.fill_guidance),
            { isOpen = !isOpen },
            Modifier.semantics { if (isOpen) collapse { true } else expand { true } },
            trailing = if (isOpen) DsIcons.KeyboardArrowUp else DsIcons.ExpandMore
        )
        if (isOpen) FormWords(text, colour = Ds.colours.muted)
    }
}

@Composable
private fun Control(asked: Asked) {
    val question = asked.question
    missing(question.type, question.appearance)?.let {
        FaultLine(asked)
        DsNotice(words(R.string.android_question_not_yet, "what" to words(it)), tone = Tone.WARNING)
        return
    }
    when (question.type) {
        QuestionType.TEXT -> TextControl(asked)
        QuestionType.BARCODE -> CodeControl(asked)
        QuestionType.INTEGER, QuestionType.DECIMAL -> NumberControl(asked)
        QuestionType.RANGE -> RangeControl(asked)
        QuestionType.DATE, QuestionType.TIME, QuestionType.DATETIME -> WhenControl(asked)
        QuestionType.SELECT_ONE, QuestionType.SELECT_MULTIPLE -> SelectControl(asked)
        QuestionType.RANK -> RankControl(asked)
        QuestionType.GEOPOINT -> PlaceControl(asked)
        QuestionType.IMAGE -> PictureControl(asked)
        QuestionType.AUDIO, QuestionType.VIDEO, QuestionType.FILE -> FileControl(asked)
        QuestionType.ACKNOWLEDGE -> AcknowledgeControl(asked)
        QuestionType.GEOTRACE, QuestionType.GEOSHAPE -> Unit
    }
}

/** An answer to read. */
@Composable
internal fun AnswerView(gallery: Gallery, question: QuestionNode) {
    val answer = question.answer
    when {
        answer == null -> Text(words(R.string.fill_not_answered), color = Ds.colours.muted, style = DsType.body)

        answer is Answer.File && answer.file.origin == FileOrigin.ELSEWHERE ->
            FileLine(gallery, answer.file, question.type)

        answer is Answer.File && question.type == QuestionType.IMAGE ->
            AnswerPicture(gallery, answer.file, words(R.string.fill_photo_given))

        answer is Answer.File -> FileLine(gallery, answer.file, question.type)

        answer is Answer.Place -> PlaceCard(answer.point)

        else -> Text(
            LocalContext.current.said(question),
            style = DsType.bodyL.copy(fontWeight = DsTokens.weightStrong)
        )
    }
}
