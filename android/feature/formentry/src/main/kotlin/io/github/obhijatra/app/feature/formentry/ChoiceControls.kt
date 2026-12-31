// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.input.InputMode
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalInputModeManager
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.core.designsystem.ButtonKind
import io.github.obhijatra.app.core.designsystem.DsActionArea
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsIconButton
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsOption
import io.github.obhijatra.app.core.designsystem.DsSaid
import io.github.obhijatra.app.core.designsystem.DsScreen
import io.github.obhijatra.app.core.designsystem.DsSearchField
import io.github.obhijatra.app.core.designsystem.DsShapes
import io.github.obhijatra.app.core.designsystem.DsTopBar
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.Leave
import io.github.obhijatra.app.core.designsystem.OptionKind
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.Choice
import io.github.obhijatra.app.engine.api.Media
import io.github.obhijatra.app.engine.api.QuestionNode
import io.github.obhijatra.app.engine.api.QuestionType
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/** From here on people search rather than scroll, and the rows are drawn only where they are seen. */
internal const val MANY = 20

/** The rows of a long list stand on the page by themselves; see [Part.Row]. */
internal fun hasOwnRows(question: QuestionNode): Boolean = isSelect(question) && !question.isReadOnly &&
    !question.appearance.minimal && (question.choices.size > MANY || question.appearance.autocomplete)

internal fun isSelect(question: QuestionNode): Boolean =
    question.type == QuestionType.SELECT_ONE || question.type == QuestionType.SELECT_MULTIPLE

internal val Asked.chosen: Set<String>
    get() = when (val answer = answer) {
        is Answer.One -> setOf(answer.value)
        is Answer.Several -> answer.values.toSet()
        else -> emptySet()
    }

internal fun Asked.choose(value: String, isOn: Boolean) {
    if (question.type == QuestionType.SELECT_ONE) {
        form.answers.give(question, Answer.One(value), goOn = question.appearance.quick && isAlone)
        return
    }
    val before = (answer as? Answer.Several)?.values.orEmpty() - value
    give((if (isOn) before + value else before).ifEmpty { null }?.let(Answer::Several))
}

/** One of several, or any number of them. A long list has only its heading here. */
@Composable
internal fun SelectControl(asked: Asked) {
    val question = asked.question
    FaultLine(asked)
    if (question.appearance.imageMap && question.media.image?.endsWith(".svg", ignoreCase = true) == true) {
        Example(words(R.string.fill_image_map_missing))
    }
    when {
        question.choices.isEmpty() -> DsNotice(words(R.string.fill_no_choices))

        question.appearance.minimal -> {
            val names = chosenNames(asked)
            val isMany = question.type == QuestionType.SELECT_MULTIPLE
            PickBox(
                asked.label,
                names.ifEmpty { null }?.let(formats()::list),
                {
                    asked.form.answers.touch(question.id)
                    asked.form.cover = Cover.Choices(question.id)
                },
                empty = words(if (isMany) R.string.fill_choose_some else R.string.fill_choose_one)
            )
        }

        !hasOwnRows(question) -> Column(
            if (question.type == QuestionType.SELECT_ONE) Modifier.selectableGroup() else Modifier,
            verticalArrangement = Arrangement.spacedBy(DsTokens.space8)
        ) {
            for (choice in question.choices) key(choice.value) { ChoiceRow(asked, choice) }
        }
    }
}

internal fun nameOf(choice: Choice): String = choice.label.said() ?: choice.value

@Composable
private fun chosenNames(asked: Asked): List<String> {
    val chosen = asked.chosen
    return asked.question.choices.filter { it.value in chosen }.map(LocalContext.current::titleOf)
}

@Composable
internal fun ChoiceRow(asked: Asked, choice: Choice, modifier: Modifier = Modifier, onChosen: () -> Unit = {}) {
    val isOne = asked.question.type == QuestionType.SELECT_ONE
    val media = choice.media
    val name = nameOf(choice)
    val gallery = asked.form.gallery
    val picture = media.image?.let { pictureOfForm(gallery.pictures, it, PictureSide.THUMB) }
    val isSilent = gallery.sounds.isFailed(media.audio)
    val hasNoRoom = picture == Shown.TooLarge || (isSilent && gallery.sounds.isTooLarge)
    val told = listOfNotNull(
        if (choice.isGone) words(R.string.fill_choice_gone) else null,
        if (picture == Shown.Missing) words(R.string.fill_file_missing, "name" to media.image.orEmpty()) else null,
        if (isSilent) words(R.string.fill_sound_failed, "label" to name) else null,
        if (hasNoRoom) words(R.string.android_question_too_large_here) else null
    )
    DsOption(
        name,
        choice.value in asked.chosen,
        {
            asked.choose(choice.value, it)
            onChosen()
        },
        modifier,
        if (isOne) OptionKind.ONE else OptionKind.ANY,
        supporting = told.ifEmpty { null }?.joinToString("\n"),
        picture = if (media == Media.NONE) null else ({ ChoiceMedia(gallery, media.audio, picture, name) })
    )
}

private val THUMB = 64.dp

@Composable
private fun ChoiceMedia(gallery: Gallery, sound: String?, picture: Shown?, name: String) = Row(
    horizontalArrangement = Arrangement.spacedBy(DsTokens.space8),
    verticalAlignment = Alignment.CenterVertically
) {
    if (sound != null) {
        val isPlaying = gallery.sounds.playing == "form/$sound"
        DsIconButton(
            if (isPlaying) DsIcons.Pause else DsIcons.PlayArrow,
            words(if (isPlaying) R.string.fill_sound_stop else R.string.fill_sound_play, "label" to name),
            { gallery.sounds.ofForm(sound) }
        )
    }
    when (picture) {
        is Shown.Ready ->
            Image(picture.picture, null, Modifier.size(THUMB).clip(DsShapes.xs), contentScale = ContentScale.Fit)

        // Its place is kept, so that no row moves away under a finger when it comes.
        Shown.Loading -> Spacer(Modifier.size(THUMB))

        Shown.Missing, Shown.TooLarge, null -> Unit
    }
}

/** Those of [choices] that fit what is typed into [query], a moment after the last letter. */
@Composable
internal fun rememberFound(choices: List<Choice>, query: TextFieldState): List<Choice> {
    var found by remember(choices) { mutableStateOf(if (query.text.isBlank()) choices else emptyList()) }
    LaunchedEffect(choices, query) {
        val texts by lazy { choices.associateWith { forSearch("${it.label.plain} ${it.value}") } }
        snapshotFlow { query.text.toString() }.collectLatest { text ->
            if (text.isBlank()) {
                found = choices
            } else {
                delay(SEARCH_WAIT)
                found = withContext(Dispatchers.Default) { found(choices, text) { texts.getValue(it) } }
            }
        }
    }
    return found
}

private const val SEARCH_WAIT = 150L

/** "I have read this": a tick that says the person has seen something. */
@Composable
internal fun AcknowledgeControl(asked: Asked) {
    FaultLine(asked)
    DsOption(
        words(R.string.fill_acknowledge),
        asked.answer != null,
        { asked.give(if (it) Answer.Acknowledged else null) },
        kind = OptionKind.ANY
    )
}

/** The choices of a list that opens over the form, with a search where there are many. */
@Composable
internal fun ChoicesCover(asked: Asked, onClose: () -> Unit) {
    val question = asked.question
    val isMany = question.type == QuestionType.SELECT_MULTIPLE
    val query = remember { TextFieldState() }
    val found = rememberFound(question.choices, query)
    val scope = rememberCoroutineScope()
    val list = rememberLazyListState()
    val done = remember { FocusRequester() }
    val mode = LocalInputModeManager.current
    BackHandler(onBack = onClose)
    DsScreen(
        { DsTopBar(asked.label, leave = Leave.BACK, onLeave = onClose) },
        scroll = list,
        actions = {
            DsActionArea {
                if (asked.chosen.isNotEmpty()) {
                    DsButton(words(R.string.common_clear), {
                        // This button goes away, and what had the focus with it.
                        if (mode.inputMode == InputMode.Keyboard) done.requestFocus()
                        asked.give(null, isNews = true)
                    }, kind = ButtonKind.QUIET)
                }
                DsButton(
                    words(R.string.common_done),
                    onClose,
                    Modifier.focusRequester(done),
                    kind = ButtonKind.FILLED
                )
            }
        }
    ) {
        Box {
            LazyColumn(
                Modifier.fillMaxSize(),
                list,
                PaddingValues(DsTokens.spacePage),
                verticalArrangement = Arrangement.spacedBy(DsTokens.space8)
            ) {
                if (question.choices.size > MANY || question.appearance.autocomplete) {
                    item("search") { ChoiceSearch(query, found.size.takeIf { it < question.choices.size }) }
                    if (isMany && asked.chosen.isNotEmpty()) item("chosen") { ChosenLine(asked) }
                }
                if (found.isEmpty()) item("none") { NoMatch() }
                // By their place: a value may stand there twice, or be called as one of the lines above is.
                itemsIndexed(found, { place, _ -> place }) { _, choice ->
                    ChoiceRow(asked, choice) {
                        // One is enough, and is seen for a moment before the list closes.
                        if (!isMany) {
                            scope.launch {
                                delay(SEARCH_WAIT)
                                onClose()
                            }
                        }
                    }
                }
            }
            JustHappened(asked.form, Modifier.align(Alignment.BottomEnd))
        }
    }
}

/** @param hits how many choices were found, for those who do not see the list become shorter. */
@Composable
internal fun ChoiceSearch(query: TextFieldState, hits: Int?) = Box {
    DsSearchField(query, words(R.string.fill_choice_search))
    val said = if (hits == null || hits == 0) "" else words(R.string.common_results, "n" to hits)
    DsSaid(said, Modifier.align(Alignment.BottomEnd))
}

/** For a search without a hit. It is read out by itself: whoever types would only find it by looking for it. */
@Composable
internal fun NoMatch(modifier: Modifier = Modifier) = Text(
    words(R.string.common_no_match),
    modifier.semantics { liveRegion = LiveRegionMode.Polite },
    style = DsType.body
)

/** What is chosen already may stand far down, or not be among what was searched for. */
@Composable
internal fun ChosenLine(asked: Asked) {
    val names = chosenNames(asked)
    if (names.isNotEmpty()) Reading(words(R.string.fill_chosen), formats().list(names))
}
