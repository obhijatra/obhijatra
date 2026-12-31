// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.core.designsystem.ButtonKind
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsActionArea
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsDivider
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsProgress
import io.github.obhijatra.app.core.designsystem.DsRow
import io.github.obhijatra.app.core.designsystem.DsStatus
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.errorWords
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words

data class FirstFormsState(
    val step: Step,
    val name: String,
    /** What the server has for this person; null before it has said so. */
    val forms: List<ComingForm>?,
    /** Bytes that are here, and bytes that all forms need together. */
    val fetched: Long = 0,
    val whole: Long = 0,
    val offline: Boolean = false,
    /** The phone is on mobile data, or on Wi-Fi that somebody pays for by the byte. */
    val metered: Boolean = false,
    /** The server is being asked right now because the person wanted it. */
    val looking: Boolean = false,
    /** The code of the last error, unless it is only that there is no connection. */
    val problem: String? = null
) {
    /** A form cannot be used yet, because a large file of it waits for Wi-Fi. */
    val waitsForWifi: Boolean get() = forms.orEmpty().any { it.held && !it.ready }
}

/**
 * @property missing bytes still to come; 0 when the form is ready to be filled in.
 * @property titles what the form is called in languages for which it has a name of its own, by their code ("bn").
 * @property held a large file of it waits for Wi-Fi.
 */
data class ComingForm(
    val name: String,
    val ready: Boolean,
    val missing: Long = 0,
    val titles: Map<String, String> = emptyMap(),
    val held: Boolean = false
)

interface FirstFormsActions {
    fun goToForms()

    fun lookNow()

    /** The person has agreed to that, for this once. */
    fun fetchOverMobileData()
}

/** The end of joining: the forms come to the phone, for which nobody has to wait here. */
@Composable
fun FirstFormsScreen(state: FirstFormsState, actions: FirstFormsActions) {
    val forms = state.forms
    val allHere = !forms.isNullOrEmpty() && forms.all { it.ready }
    val stuck = state.offline || state.problem != null
    val heading = when {
        forms?.isEmpty() == true -> R.string.collect_forms_none
        allHere -> R.string.android_first_ready
        stuck || state.waitsForWifi -> R.string.android_first_waiting
        else -> R.string.collect_first_heading
    }
    BackHandler(onBack = actions::goToForms)
    StepPage(
        state.step,
        words(heading),
        null,
        {
            DsActionArea {
                if (state.waitsForWifi) {
                    DsButton(words(R.string.android_mobile_fetch), actions::fetchOverMobileData, busy = state.looking)
                } else if ((forms?.isEmpty() == true || stuck) && !allHere) {
                    DsButton(words(R.string.collect_look_now), actions::lookNow, busy = state.looking)
                }
                DsButton(words(R.string.collect_to_forms), actions::goToForms, kind = ButtonKind.FILLED)
            }
        }
    ) {
        when {
            forms?.isEmpty() == true -> Text(words(R.string.collect_forms_none_text, "name" to state.name))
            allHere -> Text(words(R.string.android_first_ready_text))
            else -> Coming(state)
        }
        if (!forms.isNullOrEmpty()) {
            Column {
                forms.forEachIndexed { i, form ->
                    if (i > 0) DsDivider()
                    FormRow(form, state.offline)
                }
            }
        }
    }
}

@Composable
private fun ColumnScope.Coming(state: FirstFormsState) {
    val known = state.whole > 0
    when {
        // What holds it up comes first. A bar that asks a server nobody can reach would only be a promise.
        state.offline -> DsNotice(words(R.string.android_first_offline), icon = DsIcons.CloudOff)

        state.problem != null -> DsNotice(errorWords(state.problem), tone = Tone.WARNING)

        state.waitsForWifi -> DsNotice(words(R.string.android_forms_wifi_text), icon = DsIcons.Schedule)

        else -> Text(words(R.string.collect_first_text))
    }
    if (known) {
        Fetched(state.fetched, state.whole)
    } else if (!state.offline && state.problem == null) {
        DsProgress(words(R.string.collect_join_asking), null)
    }
    if (!state.offline && state.problem == null) {
        if (state.waitsForWifi) {
            Text(words(R.string.collect_send_mobile_hint), color = Ds.colours.muted)
        } else if (state.metered) {
            DsNotice(words(R.string.android_first_mobile_data), icon = DsIcons.SignalCellularAlt)
        }
        Text(words(R.string.android_first_no_need_to_wait), color = Ds.colours.muted)
    }
}

@Composable
private fun Fetched(part: Long, whole: Long) {
    val formats = formats()
    DsProgress(
        words(R.string.android_first_fetched),
        part.toFloat() / whole,
        amount = words(R.string.collect_part_of, "part" to formats.bytes(part), "whole" to formats.bytes(whole))
    )
}

@Composable
private fun FormRow(form: ComingForm, offline: Boolean) {
    val missing = formats().bytes(form.missing)
    val language = LocalConfiguration.current.locales[0].language
    DsRow(
        form.titles[language]?.takeIf { it.isNotEmpty() } ?: form.name,
        supporting = when {
            form.ready -> null
            offline -> words(R.string.collect_state_offline)
            form.held -> words(R.string.collect_state_wifi)
            form.missing > 0 -> words(R.string.collect_form_coming, "size" to missing)
            else -> words(R.string.collect_form_coming_list)
        },
        icon = DsIcons.Description,
        margin = 0.dp,
        end = if (form.ready) {
            { DsStatus(words(R.string.android_form_ready), tone = Tone.SUCCESS, icon = DsIcons.CheckCircle) }
        } else {
            null
        }
    )
}
