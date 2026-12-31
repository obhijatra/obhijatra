// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import android.content.Context
import androidx.compose.foundation.relocation.BringIntoViewRequester
import androidx.compose.foundation.relocation.bringIntoViewRequester
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.input.OutputTransformation
import androidx.compose.foundation.text.input.TextFieldLineLimits
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusDirection
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.focus.onFocusEvent
import androidx.compose.ui.input.InputMode
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.platform.LocalInputModeManager
import androidx.compose.ui.text.input.ImeAction
import io.github.obhijatra.app.core.designsystem.DsError
import io.github.obhijatra.app.core.designsystem.DsTextField
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.QuestionNode
import kotlinx.coroutines.launch

/** A question on its page, as the control that answers it sees it. */
internal class Asked(
    val form: FillState,
    val question: QuestionNode,
    val focuses: Focuses,
    /** It has the screen to itself. */
    val isAlone: Boolean,
    /** Nothing to type in follows on this page. */
    val isLast: Boolean = isAlone
) {
    val answer: Answer? get() = form.answers.of(question)
    val label: String get() = nameOf(question)

    fun give(answer: Answer?, isNews: Boolean = false) = form.answers.give(question, answer, isNews = isNews)
}

/**
 * What is wrong with the answer, once the person should know. Whoever is held up by it is sent to it, and whoever has
 * gone on is told by [JustHappened]: the control that shows it does not say it as well.
 */
@Composable
internal fun Asked.fault(): String? {
    val fault = form.answers.faultOf(question) ?: return null
    LocalConfiguration.current
    return LocalContext.current.words(fault)
}

/** The mistake above a control that has no box to type in. It takes the focus when the person is held up. */
@Composable
internal fun FaultLine(asked: Asked) {
    val here = Modifier.readable(asked.focuses, asked.focuses.answer(asked.question.id))
    asked.fault()?.let { DsError(it, here, isTold = false) }
}

/**
 * The text boxes of a question; [show] writes an answer the way people type it, [read] reads it. Both follow the
 * language of the app.
 */
@Composable
internal fun Asked.typed(show: Context.(Answer?) -> List<String>, read: (List<String>) -> Reading): TypedField {
    val context = LocalContext.current
    val field = remember(question.id) { form.answers.field(question, context.show(question.answer), read) }
    LaunchedEffect(question.answer) { field.show(question.answer, context.show(question.answer)) }
    return field
}

/** One of the boxes of [field]. What stands in it is read when the focus leaves it, never at each key. */
@Composable
internal fun TypedBox(
    asked: Asked,
    field: TypedField,
    modifier: Modifier = Modifier,
    box: Int = 0,
    label: String? = null,
    hint: String? = null,
    keyboard: KeyboardOptions = KeyboardOptions.Default,
    lines: TextFieldLineLimits = TextFieldLineLimits.SingleLine,
    output: OutputTransformation? = null,
    end: (@Composable () -> Unit)? = null
) {
    val focus = LocalFocusManager.current
    val mode = LocalInputModeManager.current
    val isLastBox = box == field.boxes.lastIndex
    val goesOn = asked.isAlone && isLastBox
    val isEnd = asked.isLast && isLastBox && !asked.isAlone
    var hadFocus by remember { mutableStateOf(false) }
    val requester = if (box == 0) Modifier.focusRequester(asked.focuses.answer(asked.question.id)) else Modifier
    DsTextField(
        field.boxes[box],
        label ?: asked.label,
        modifier.wholeInView().then(requester).onFocusChanged {
            when {
                it.isFocused -> asked.form.answers.touch(asked.question.id)
                hadFocus -> asked.form.answers.leave(field)
            }
            hadFocus = it.isFocused
        },
        hint = hint,
        error = if (field.boxes.size == 1) asked.fault() else null,
        isErrorTold = false,
        lines = lines,
        keyboard = keyboard.copy(
            imeAction = when {
                lines != TextFieldLineLimits.SingleLine -> ImeAction.Default
                isEnd -> ImeAction.Done
                else -> ImeAction.Next
            }
        ),
        onDone = {
            when {
                goesOn -> asked.form.next()

                isEnd -> {
                    asked.form.answers.checkNow(asked.question.id)
                    // The phone's own keyboard goes away. Without a focus the next key of another one would begin at the
                    // top of the screen, where it closes the form.
                    if (mode.inputMode == InputMode.Keyboard) {
                        focus.moveFocus(FocusDirection.Next)
                    } else {
                        focus.clearFocus()
                    }
                }

                else -> focus.moveFocus(FocusDirection.Next)
            }
        },
        output = output,
        hideLabel = label == null,
        end = end
    )
}

/** The text field itself only brings the line into view that is typed in, not its edges and what stands below. */
@Composable
private fun Modifier.wholeInView(): Modifier {
    val into = remember { BringIntoViewRequester() }
    val scope = rememberCoroutineScope()
    return bringIntoViewRequester(into).onFocusEvent { if (it.hasFocus) scope.launch { into.bringIntoView() } }
}
