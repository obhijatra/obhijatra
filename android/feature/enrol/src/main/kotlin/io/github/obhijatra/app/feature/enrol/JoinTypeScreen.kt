// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.KeyboardType
import io.github.obhijatra.app.core.designsystem.ButtonKind
import io.github.obhijatra.app.core.designsystem.DsActionArea
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsTextField
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.designsystem.leaveToBeHeardAgain
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.errorWords
import io.github.obhijatra.app.core.strings.words

data class JoinTypeState(
    val step: Step,
    /** What is typed lives as long as the attempt to join, and never in the phone's saved state. */
    val address: TextFieldState,
    val code: TextFieldState,
    /** The code of an error: "bad_link" is about the address and "bad_code" about the code. */
    val problem: String? = null
)

interface JoinTypeActions {
    fun back()

    /** Reads what is typed. An address with a code in it is a whole link and is read as one. */
    fun goOn()
}

/** True for a whole link, as people get it in a message, where only an address is asked for. */
internal fun holdsCode(address: CharSequence): Boolean = "#e=" in address

/** For the address and the code as they stand under the picture of the code. */
@Composable
fun JoinTypeScreen(state: JoinTypeState, actions: JoinTypeActions) {
    val address = remember { FocusRequester() }
    val code = remember { FocusRequester() }
    val whole = holdsCode(state.address.text)
    val wrongAddress = state.problem == "bad_link"
    val wrongCode = state.problem == "bad_code" && !whole
    // Counted, because the second time may end in the same mistake.
    var presses by remember { mutableIntStateOf(0) }
    val goOn = {
        presses++
        actions.goOn()
    }
    val focus = LocalFocusManager.current
    val context = LocalContext.current
    LaunchedEffect(state.problem, presses) {
        val wrong = if (wrongAddress) {
            address
        } else if (wrongCode) {
            code
        } else {
            return@LaunchedEffect
        }
        focus.leaveToBeHeardAgain(context)
        wrong.requestFocus()
    }
    StepPage(
        state.step,
        words(R.string.collect_join_type),
        actions::back,
        { DsActionArea { DsButton(words(R.string.common_continue), goOn, kind = ButtonKind.FILLED) } }
    ) {
        Text(words(R.string.collect_join_type_intro))
        if (state.problem != null && !wrongAddress && !wrongCode) {
            DsNotice(errorWords(state.problem, triesAgain = false), tone = Tone.ERROR)
        }
        DsTextField(
            state.address,
            words(R.string.collect_server_address),
            Modifier.focusRequester(address),
            hint = words(R.string.collect_server_address_hint),
            error = if (wrongAddress) words(R.string.collect_server_address_wrong) else null,
            keyboard = KeyboardOptions(
                autoCorrectEnabled = false,
                keyboardType = KeyboardType.Uri,
                imeAction = if (whole) ImeAction.Go else ImeAction.Next
            ),
            onDone = if (whole) goOn else null
        )
        if (whole) {
            Text(words(R.string.android_join_link_has_code))
        } else {
            DsTextField(
                state.code,
                words(R.string.collect_code),
                Modifier.focusRequester(code).padding(top = DsTokens.space8),
                hint = words(R.string.collect_code_hint),
                error = if (wrongCode) words(R.string.device_bad_code) else null,
                keyboard = KeyboardOptions(
                    KeyboardCapitalization.Characters,
                    autoCorrectEnabled = false,
                    keyboardType = KeyboardType.Ascii,
                    imeAction = ImeAction.Go
                ),
                onDone = goOn,
                code = true
            )
        }
    }
}
