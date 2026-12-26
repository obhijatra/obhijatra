// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.annotation.StringRes
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.core.designsystem.ButtonKind
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsDialog
import io.github.obhijatra.app.core.designsystem.DsDivider
import io.github.obhijatra.app.core.designsystem.DsIcon
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsOption
import io.github.obhijatra.app.core.designsystem.DsRow
import io.github.obhijatra.app.core.designsystem.DsSheet
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.engine.api.Language
import io.github.obhijatra.app.engine.api.QuestionNode
import java.time.Instant
import java.time.ZoneId

/** What stands over the form for a moment: the menu and what it opens. */
internal enum class Panel { MENU, LEAVE, LANGUAGE, LOOKS, HELP, DISCARD }

@Composable
internal fun Panels(
    state: FillState,
    title: String,
    panel: Panel?,
    help: (@Composable () -> Unit)?,
    looks: (@Composable () -> Unit)?,
    onPanel: (Panel?) -> Unit
) {
    val close = { onPanel(null) }
    when (panel) {
        Panel.MENU -> MenuSheet(state, title, looks != null, onPanel)

        Panel.LEAVE -> LeaveSheet(state, onPanel)

        Panel.LANGUAGE ->
            LanguageSheet(state.definition.languages, state.view.screen.language, close, state::speak)

        Panel.LOOKS -> DsSheet(words(R.string.fill_looks), close) { looks?.invoke() }

        Panel.HELP -> DsSheet(words(R.string.fill_help_title), close) {
            help?.invoke()
            HELP.forEach { Text(words(it), style = DsType.body) }
        }

        Panel.DISCARD, null -> Unit
    }
    if (panel == Panel.DISCARD || state.isDiscarding) {
        DsDialog(
            words(R.string.fill_discard_ask),
            words(R.string.fill_discard_yes),
            {
                close()
                state.discard()
            },
            close,
            text = words(R.string.fill_discard_text),
            dangerous = true,
            busy = state.isDiscarding
        )
    }
}

private val HELP = listOf(
    R.string.fill_help_move,
    R.string.fill_help_saved,
    R.string.fill_help_contents,
    R.string.fill_help_problem
)

/** Always the same lines in the same order; what does not apply is there but cannot be pressed. */
@Composable
private fun MenuSheet(state: FillState, title: String, hasLooks: Boolean, onPanel: (Panel?) -> Unit) {
    val languages = state.definition.languages.filter { it.name.isNotEmpty() }
    val canClear = clearable(state)
    DsSheet(title, { onPanel(null) }) {
        Column {
            MenuRow(DsIcons.Toc, R.string.fill_contents) {
                onPanel(null)
                state.cover = Cover.Contents
            }
            MenuRow(
                DsIcons.Translate,
                R.string.fill_form_language,
                if (languages.size < 2) words(R.string.fill_one_language) else languageName(state.view.screen.language),
                languages.size > 1
            ) { onPanel(Panel.LANGUAGE) }
            if (hasLooks) MenuRow(DsIcons.FormatSize, R.string.fill_looks) { onPanel(Panel.LOOKS) }
            MenuRow(
                DsIcons.Backspace,
                R.string.fill_clear_answer,
                if (canClear == null) words(R.string.fill_nothing_to_clear) else null,
                canClear != null
            ) {
                onPanel(null)
                canClear?.let { state.answers.clear(it.id) }
            }
            MenuRow(DsIcons.Help, R.string.common_help) { onPanel(Panel.HELP) }
            DsDivider()
            MenuRow(DsIcons.Save, if (state.hasAnswers) R.string.fill_save_and_close else R.string.fill_close_form) {
                onPanel(null)
                state.leave()
            }
            // What came back from the office is not this person's to throw away.
            if (state.correction == null) {
                MenuRow(DsIcons.Delete, R.string.fill_discard) { onPanel(Panel.DISCARD) }
            }
        }
        Text(savedLine(state), color = Ds.colours.muted, style = DsType.caption)
    }
}

@Composable
private fun MenuRow(
    icon: DsIcon,
    @StringRes title: Int,
    supporting: String? = null,
    enabled: Boolean = true,
    onClick: () -> Unit
) = DsRow(words(title), supporting = supporting, icon = icon, onClick = onClick, enabled = enabled, margin = 0.dp)

/** The question that the person is at, if there is something to take out of it. */
private fun clearable(state: FillState): QuestionNode? {
    if (state.view.stand != Stand.PAGE) return null
    val question = state.answers.current?.let(state::questionNow)?.takeIf { !it.isReadOnly } ?: return null
    return question.takeIf { it.answer != null || state.answers.unread(it.id) != null }
}

@Composable
private fun savedLine(state: FillState): String {
    val at = state.save.savedAt
    return when {
        state.save.failure != null -> words(R.string.fill_saved_not)

        at == null -> words(R.string.fill_saved_none)

        else -> {
            val time = Instant.ofEpochMilli(at).atZone(ZoneId.systemDefault()).toLocalTime()
            words(R.string.fill_saved, "time" to formats().time(time))
        }
    }
}

/** Back at the first question leads out of the form, but never by accident. */
@Composable
private fun LeaveSheet(state: FillState, onPanel: (Panel?) -> Unit) =
    DsSheet(words(R.string.android_form_leave_ask), { onPanel(null) }) {
        Text(words(R.string.fill_about_draft), style = DsType.body)
        Column(verticalArrangement = Arrangement.spacedBy(DsTokens.space8)) {
            DsButton(
                words(R.string.fill_save_draft),
                {
                    onPanel(null)
                    state.leave()
                },
                kind = ButtonKind.FILLED,
                wide = true
            )
            DsButton(words(R.string.common_continue), { onPanel(null) }, wide = true)
            if (state.correction == null) {
                DsButton(
                    words(R.string.fill_discard),
                    { onPanel(Panel.DISCARD) },
                    kind = ButtonKind.QUIET_DANGER,
                    icon = DsIcons.Delete,
                    wide = true
                )
            }
        }
    }

@Composable
internal fun LanguageSheet(languages: List<Language>, chosen: String, onClose: () -> Unit, onChoose: (String) -> Unit) =
    DsSheet(words(R.string.fill_form_language), onClose) {
        Column(Modifier.selectableGroup(), Arrangement.spacedBy(DsTokens.space8)) {
            for (language in languages) {
                DsOption(
                    languageName(language.name),
                    language.name == chosen,
                    {
                        onClose()
                        onChoose(language.name)
                    }
                )
            }
        }
    }
