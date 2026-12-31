// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.activity.compose.BackHandler
import androidx.compose.animation.AnimatedContent
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInHorizontally
import androidx.compose.animation.slideOutHorizontally
import androidx.compose.animation.togetherWith
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.SnackbarDuration
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.SnackbarResult
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.saveable.rememberSaveableStateHolder
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.intl.LocaleList
import androidx.compose.ui.unit.IntOffset
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.compose.LifecycleEventEffect
import io.github.obhijatra.app.core.designsystem.ButtonKind
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsActionArea
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsDialog
import io.github.obhijatra.app.core.designsystem.DsIconButton
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsProgressLine
import io.github.obhijatra.app.core.designsystem.DsScreen
import io.github.obhijatra.app.core.designsystem.DsTopBar
import io.github.obhijatra.app.core.designsystem.Leave
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words
import kotlinx.coroutines.delay

/**
 * A form that is being filled in, over the whole screen. Put nothing else beside it.
 *
 * @param state made with [FillState.open]; it must outlive the screen, and knows the [FillHost].
 * @param title what the app calls the form elsewhere, which may be in another language than the form itself.
 * @param subtitle stands under the name of the form, to tell this record from others.
 * @param afterFinishing what the last page says once the form has been finished, instead of our own words.
 * @param help whom to call when stuck, above our own advice.
 * @param looks the settings for the size of the text and the colours. Without them the menu does not offer any.
 * @param swipes a finger that moves across a page leads to the next question or back, besides the buttons.
 */
@Composable
fun FormFiller(
    state: FillState,
    modifier: Modifier = Modifier,
    title: String = state.definition.title,
    subtitle: String? = state.recordName,
    afterFinishing: AfterFinishing? = null,
    help: (@Composable () -> Unit)? = null,
    looks: (@Composable () -> Unit)? = null,
    swipes: Boolean = false
) {
    LifecycleEventEffect(Lifecycle.Event.ON_STOP) { state.keepSoon() }
    DisposableEffect(state) {
        state.host.answersOnScreen(true)
        onDispose { state.host.answersOnScreen(false) }
    }
    val spoken = languageTagOf(state.definition.languages, state.view.screen.language)
    CompositionLocalProvider(LocalFormLanguage provides spoken?.let { LocaleList(it) }) {
        // What is open on the form stays open under what covers it.
        val form = rememberSaveableStateHolder()
        Box(modifier) {
            val cover = state.cover
            if (cover == null) {
                form.SaveableStateProvider("form") { Form(state, title, subtitle, afterFinishing, help, looks, swipes) }
            } else {
                CoverOver(state, cover)
            }
        }
    }
}

/** The last page, when the app around the form knows more about what comes now. */
class AfterFinishing(
    val heading: String,
    /** What happens to the record from here on. */
    val text: String,
    /** One or two buttons, each with a way on or out. */
    val actions: @Composable () -> Unit
)

@Composable
private fun Form(
    state: FillState,
    title: String,
    subtitle: String?,
    afterFinishing: AfterFinishing?,
    help: (@Composable () -> Unit)?,
    looks: (@Composable () -> Unit)?,
    swipes: Boolean
) {
    val view = state.view
    var panel by rememberSaveable { mutableStateOf<Panel?>(null) }
    val snackbars = remember { SnackbarHostState() }
    val leave = { if (state.hasAnswers) panel = Panel.LEAVE else state.leave() }
    BackHandler {
        when {
            view.stand == Stand.FINISHED -> state.leave()
            view.stand == Stand.REQUEST -> leave()
            state.isAnswering -> state.toRequest()
            view.screen.isFirst && state.request == null -> leave()
            else -> state.previous()
        }
    }
    DsScreen(
        {
            val isOver = view.stand == Stand.FINISHED
            DsTopBar(
                title,
                subtitle = subtitle,
                leave = if (isOver) null else Leave.CLOSE,
                leaveLabel = words(if (state.hasAnswers) R.string.fill_save_and_close else R.string.fill_close_form),
                onLeave = state::leave,
                actions = {
                    if (!isOver) {
                        DsIconButton(
                            DsIcons.MoreVert,
                            words(R.string.common_more_options),
                            { panel = Panel.MENU },
                            enabled = !state.isFinishing
                        )
                    }
                }
            )
        },
        scroll = view.list,
        actions = { FormActions(state, afterFinishing) },
        snackbars = snackbars
    ) {
        Column {
            if (view.stand == Stand.PAGE) {
                val far = words(R.string.fill_progress)
                DsProgressLine(view.screen.progress, Modifier.fillMaxWidth().semantics { contentDescription = far })
            }
            Finishing(state)
            Box((if (swipes) Modifier.swiped(state) else Modifier).inert(state.isFinishing)) {
                Stands(state, afterFinishing)
                JustHappened(state, Modifier.align(Alignment.BottomEnd))
            }
        }
    }
    Panels(state, title, panel, help, looks) { panel = it }
    AddingDialog(state)
    RemovingDialog(state)
    UndoBar(state, snackbars)
    PlaceWithoutAsking(state)
}

/** The page slides a little in the direction in which the person goes. */
@Composable
private fun Stands(state: FillState, afterFinishing: AfterFinishing?) {
    val shift = if (Ds.still) 0 else with(LocalDensity.current) { DsTokens.motionQuestionShift.roundToPx() }
    val fade = Ds.fade<Float>()
    val movement = Ds.movement<IntOffset>(DsTokens.motionEffectsDefault)
    AnimatedContent(
        state.view,
        Modifier.fillMaxSize(),
        transitionSpec = {
            val way = if (state.arrival.isForward) shift else -shift
            (fadeIn(fade) + slideInHorizontally(movement) { way }) togetherWith
                (fadeOut(fade) + slideOutHorizontally(movement) { -way })
        },
        contentKey = { it.key },
        label = "page"
    ) { view ->
        when (view.stand) {
            Stand.PAGE -> PageView(state, view)
            Stand.END -> EndPage(state, view)
            Stand.REQUEST -> RequestPage(state, view)
            Stand.FINISHED -> FinishedPage(state, view, afterFinishing)
        }
    }
}

/** Where a thumb reaches: back and on, and at the end what can be done with the form. */
@Composable
private fun FormActions(state: FillState, afterFinishing: AfterFinishing?) = DsActionArea {
    val view = state.view
    val endings = Endings.of(state)
    when {
        view.stand == Stand.FINISHED ->
            afterFinishing?.actions?.invoke()
                ?: DsButton(words(R.string.common_close), state::leave, kind = ButtonKind.FILLED)

        state.isAnswering -> {
            if (view.stand != Stand.REQUEST) {
                DsButton(words(R.string.fill_request_back), state::toRequest, icon = DsIcons.ArrowBack)
            }
            FinishButton(state, endings)
        }

        view.stand == Stand.END -> {
            if (state.correction == null) {
                DsButton(words(R.string.fill_save_draft), state::leave, kind = ButtonKind.TONAL)
            } else {
                PreviousButton(state)
            }
            FinishButton(state, endings)
        }

        else -> {
            if (!view.screen.isFirst || state.request != null) PreviousButton(state)
            DsButton(
                words(R.string.common_next),
                state::next,
                kind = ButtonKind.FILLED,
                trailing = DsIcons.ArrowForward,
                busy = isSlow(state.isMoving)
            )
        }
    }
}

@Composable
private fun PreviousButton(state: FillState) =
    DsButton(words(R.string.common_previous), state::previous, icon = DsIcons.ArrowBack)

@Composable
private fun FinishButton(state: FillState, endings: Endings) =
    DsButton(words(endings.finish), state::finish, kind = ButtonKind.FILLED, busy = state.isFinishing)

/**
 * What is answered while the record is being stored would be in no record at all. So the form takes no more, and says
 * why.
 */
@Composable
private fun Finishing(state: FillState) {
    val focus = LocalFocusManager.current
    LaunchedEffect(state.isFinishing) { if (state.isFinishing) focus.clearFocus() }
    if (isSlow(state.isFinishing)) {
        DsNotice(words(R.string.fill_finishing), Modifier.padding(DsTokens.space8))
    }
}

/** Nothing in it can be pressed, by a finger or with a screen reader. */
private fun Modifier.inert(isInert: Boolean): Modifier = if (!isInert) {
    this
} else {
    clearAndSetSemantics { }.pointerInput(Unit) {
        awaitPointerEventScope {
            while (true) awaitPointerEvent(PointerEventPass.Initial).changes.forEach { it.consume() }
        }
    }
}

/** Most work is done before anyone could see a sign of it, which would only flicker. */
@Composable
private fun isSlow(isWorking: Boolean): Boolean {
    val isSlow by produceState(false, isWorking) {
        value = false
        if (isWorking) {
            delay(SLOW)
            value = true
        }
    }
    return isSlow
}

private const val SLOW = 400L

/** After the last question about one entry: is there another? */
@Composable
private fun AddingDialog(state: FillState) {
    val repeat = state.adding ?: return
    DsDialog(
        words(R.string.fill_add_another, "label" to LocalContext.current.entryName(repeat.label)),
        words(R.string.common_add),
        { state.answerAdding(true) },
        state::forgetAdding,
        text = words(R.string.fill_added_so_far, "n" to repeat.entries),
        dismiss = null
    ) {
        DsButton(words(R.string.fill_add_no), { state.answerAdding(false) }, wide = true)
    }
}

@Composable
private fun RemovingDialog(state: FillState) {
    val asked = state.entries.asked ?: return
    val title = LocalContext.current.entryTitle(asked.entry, asked.repeat)
    DsDialog(
        words(R.string.fill_entry_delete_ask, "title" to title),
        words(R.string.fill_entry_remove),
        { state.entries.answer(true) },
        { state.entries.answer(false) },
        text = words(R.string.fill_entry_delete_text, "n" to asked.answers),
        dangerous = true
    )
}

@Composable
private fun UndoBar(state: FillState, snackbars: SnackbarHostState) {
    val undo = state.entries.undo ?: return
    val removed =
        words(R.string.fill_entry_removed, "title" to LocalContext.current.entryTitle(undo.entry, undo.repeat))
    val putBack = words(R.string.common_undo)
    LaunchedEffect(undo) {
        when (snackbars.showSnackbar(removed, putBack, duration = SnackbarDuration.Long)) {
            SnackbarResult.ActionPerformed -> state.entries.putBack()
            SnackbarResult.Dismissed -> state.entries.forgetUndo()
        }
    }
}
