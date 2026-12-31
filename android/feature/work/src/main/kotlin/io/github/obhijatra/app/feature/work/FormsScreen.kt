// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsCard
import io.github.obhijatra.app.core.designsystem.DsEmpty
import io.github.obhijatra.app.core.designsystem.DsHeading
import io.github.obhijatra.app.core.designsystem.DsIcon
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsRow
import io.github.obhijatra.app.core.designsystem.DsSearchField
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words

/**
 * A record that the office has sent back, with what it wrote about it.
 *
 * @property title null when it cannot be read any more.
 */
@Immutable
data class CorrectionItem(val record: String, val title: String?, val form: FormName?, val note: String)

/**
 * @property told the server has said at least once which forms there are. Until then an empty list means nothing.
 * @property projects their names by their ID.
 * @property drafts the newest first.
 */
@Immutable
data class FormsPage(
    val told: Boolean = true,
    val forms: List<FormItem> = emptyList(),
    val projects: Map<String, String> = emptyMap(),
    val drafts: List<DraftItem> = emptyList(),
    val corrections: List<CorrectionItem> = emptyList()
)

/** @property person the name of whoever is working. */
@Immutable
data class FormsState(
    val person: String,
    val warnings: Warnings = Warnings(),
    val page: Loaded<FormsPage> = Loaded.Soon
)

/** So many corrections stand on the page at first; the forms must stay in reach. */
private const val FEW = 2

/** The first screen: what the office asks to correct, what was begun, and the forms. */
@Composable
fun FormsScreen(state: FormsState, frame: Frame, actions: FrameActions, onRetry: () -> Unit = {}) {
    val scroll = rememberLazyListState()
    val search = remember { TextFieldState() }
    var allCorrections by rememberSaveable { mutableStateOf(false) }
    val speaker = speaker()
    val now = rememberNow()
    val page = state.page.orNull()
    val typed = search.text.toString()
    val shown = remember(page, typed, speaker) {
        page?.run { byProject(forms.filter { matches(speaker.shown(it.name), typed) }, projects) }.orEmpty()
    }
    val noted = speaker.notices(state.warnings, frame.sending, now).isNotEmpty()
    MainScreen(WorkPlace.Main.FORMS, frame, actions, scroll) {
        RowsPage(scroll) {
            stale(state.page, onRetry)
            if (frame.sending.networkClosed) part("network") { NetworkNotice(actions.networkOpened) }
            if (noted) part("notices") { Notices(state.warnings, frame.sending, actions.go) }
            if (page == null) {
                item("page") { WhenHere(state.page, onRetry) {} }
                return@RowsPage
            }
            corrections(page.corrections, allCorrections, { allCorrections = true }, actions.go)
            if (page.drafts.isNotEmpty()) part("draft") { GoOn(page.drafts, now, actions.go) }
            if (page.forms.size > MANY) {
                part("search") { DsSearchField(search, words(R.string.collect_forms_search)) }
            }
            for (project in shown) projectForms(project, state.warnings.appTooOld, frame.sending.formsHeld, actions.go)
            when {
                page.forms.isEmpty() -> part("none") { NoForms(page.told, state.person, frame, actions) }

                shown.isEmpty() -> part("none found") {
                    Quiet(
                        words(R.string.collect_forms_none_found),
                        Modifier.semantics { liveRegion = LiveRegionMode.Polite }
                    )
                }
            }
        }
    }
}

private fun LazyListScope.projectForms(
    project: ProjectForms,
    tooOld: Boolean,
    held: Boolean,
    onGo: (WorkPlace) -> Unit
) {
    if (project.name.isNotEmpty()) {
        part("project ${project.id}", below = 0.dp, above = DsTokens.space8) { DsHeading(project.name) }
    }
    rows(project.forms, { "form ${it.id}" }, BESIDE_SIGN) { form ->
        DsRow(
            form.name.shown(),
            supporting = speaker().note(form, held),
            icon = if (form.ready) DsIcons.Description else DsIcons.Download,
            onClick = form.leadsTo(tooOld, held)?.let { { onGo(it) } }
        )
    }
}

private fun LazyListScope.corrections(
    corrections: List<CorrectionItem>,
    all: Boolean,
    onAll: () -> Unit,
    onGo: (WorkPlace) -> Unit
) {
    for (c in if (all) corrections else corrections.take(FEW)) {
        part("correct ${c.record}") {
            Callout(
                DsIcons.Flag,
                Ds.colours.warning,
                words(R.string.collect_to_correct),
                speaker().titleOf(c.title),
                shortened(c.note).ifEmpty { c.form?.shown().orEmpty() }
            ) { onGo(WorkPlace.Record(c.record)) }
        }
    }
    if (!all && corrections.size > FEW) {
        part("more corrections") {
            QuietButton(words(R.string.collect_records_more, "n" to corrections.size - FEW), onAll)
        }
    }
}

/** The draft that was changed last, and the way to the others. */
@Composable
private fun GoOn(drafts: List<DraftItem>, now: Long, onGo: (WorkPlace) -> Unit) {
    val newest = drafts.first()
    Callout(
        DsIcons.EditNote,
        Ds.colours.muted,
        words(R.string.collect_go_on),
        speaker().titleOf(newest.title),
        newest.line(now),
        quiet = true
    ) { onGo(WorkPlace.Draft(newest.id)) }
    if (drafts.size > 1) {
        QuietButton(words(R.string.collect_all_drafts, "n" to drafts.size)) { onGo(WorkPlace.Main.DRAFTS) }
    }
}

/** One thing that comes before the forms: why it is here, what it is, and more about it. */
@Composable
private fun Callout(
    icon: DsIcon,
    signColour: Color,
    why: String,
    title: String,
    text: String,
    quiet: Boolean = false,
    onClick: () -> Unit
) = DsCard(quiet = quiet, onClick = onClick) {
    Row(horizontalArrangement = Arrangement.spacedBy(DsTokens.space16)) {
        DsIcon(icon, colour = signColour)
        Column(Modifier.weight(1f)) {
            Text(why, color = Ds.colours.muted, style = DsType.caption)
            Text(title, style = DsType.titleS)
            if (text.isNotEmpty()) {
                Text(text, Modifier.padding(top = DsTokens.space4), color = Ds.colours.muted, style = DsType.body)
            }
        }
    }
}

@Composable
private fun NoForms(told: Boolean, person: String, frame: Frame, actions: FrameActions) {
    DsEmpty(
        words(
            when {
                told -> R.string.collect_forms_none
                frame.sending.connection == Connection.OFFLINE -> R.string.android_first_waiting
                else -> R.string.collect_first_heading
            }
        ),
        text = if (told) {
            words(R.string.collect_forms_none_text, "name" to person)
        } else {
            words(R.string.collect_first_text)
        },
        icon = if (told) DsIcons.Description else DsIcons.Download
    )
    DsButton(
        words(R.string.collect_look_now),
        { actions.sendNow(false) },
        icon = DsIcons.Sync,
        busy = frame.sendNow.busy
    )
}
