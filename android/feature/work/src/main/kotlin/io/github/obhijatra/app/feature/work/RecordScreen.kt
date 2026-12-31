// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import android.content.Context
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import io.github.obhijatra.app.core.designsystem.ButtonKind
import io.github.obhijatra.app.core.designsystem.DsActionArea
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsDialog
import io.github.obhijatra.app.core.designsystem.DsEmpty
import io.github.obhijatra.app.core.designsystem.DsHeading
import io.github.obhijatra.app.core.designsystem.DsIcon
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsProgress
import io.github.obhijatra.app.core.designsystem.DsRow
import io.github.obhijatra.app.core.designsystem.DsStatus
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.RecordState
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.DateStyle
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.errorWords
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.reasonWords
import io.github.obhijatra.app.core.strings.words

/** The same form in another project, as which a record can be sent whose own form the server does not know. */
@Immutable
data class FormChoice(val form: String, val name: String, val version: String, val project: String)

/** @property finished otherwise it is still a draft. */
@Immutable
data class CorrectionOf(val record: String, val finished: Boolean)

/**
 * One finished record and all that is known about it.
 *
 * @property form the ID of its form.
 * @property files how many photos and other files belong to it.
 * @property note what the office wrote about it, or "".
 * @property isCorrection it corrects an earlier record.
 * @property corrects the ID of that record if it is still on this phone, or null.
 * @property correction the newest record that corrects this one, or null.
 * @property mayCorrect the person may begin a correction now.
 * @property endToEnd only the holders of the keys can read it.
 * @property hasKeysToSee its form is still on this phone, and with it the keys that are in use now.
 * @property listsWaiting the office has not dealt with what it changes in a shared list.
 * @property elsewhere the person has sent a newer revision from another phone.
 * @property gone the server does not have it any more.
 * @property choices see [FormChoice]; empty in all ordinary cases.
 */
@Immutable
data class RecordPage(
    val record: RecordItem,
    val form: String,
    val files: Int = 0,
    val note: String = "",
    val isCorrection: Boolean = false,
    val corrects: String? = null,
    val correction: CorrectionOf? = null,
    val mayCorrect: Boolean = false,
    val endToEnd: Boolean = false,
    val hasKeysToSee: Boolean = endToEnd,
    val listsWaiting: Boolean = false,
    val elsewhere: Boolean = false,
    val gone: Boolean = false,
    val choices: List<FormChoice> = emptyList()
) {
    val corrected: Boolean get() = correction?.finished == true

    /** The office wants something of the person, and they have not done it yet. */
    val asks: Boolean get() = record.review == Review.HAS_ISSUES && !corrected
}

/**
 * @property busy it is being sent because the person asked for it.
 * @property problem the code of what went wrong with that, or null.
 * @property handedIn what the record was until a moment ago, if it was sent while the page was open and the form keeps
 *   no copies.
 */
@Immutable
data class RecordScreenState(
    val sending: Sending = Sending(),
    val page: Loaded<RecordPage> = Loaded.Soon,
    val busy: Boolean = false,
    val problem: String? = null,
    val handedIn: RecordItem? = null
)

class RecordActions(
    val go: (WorkPlace) -> Unit = {},
    val back: () -> Unit = {},
    val sendAgain: () -> Unit = {},
    /** Is called with the ID of the form once the person has confirmed it. */
    val sendAs: (form: String) -> Unit = {},
    val retry: () -> Unit = {}
)

/** One finished record: how far it has come, what the office says about it, and the way to its answers. */
@Composable
fun RecordScreen(state: RecordScreenState, actions: RecordActions) {
    val scroll = rememberLazyListState()
    val now = rememberNow()
    val page = state.page.orNull()
    val record = page?.record ?: state.handedIn
    val speaker = speaker()
    var asked by remember { mutableStateOf<FormChoice?>(null) }
    UpFor(state.problem, scroll)
    SubScreen(
        record?.let { speaker.titleOf(it.title) } ?: words(R.string.collect_record),
        actions.back,
        scroll,
        subtitle = record?.form?.shown(),
        actions = page?.takeIf { it.hasActions() }?.let { { Foot(it, state.busy, actions) } }
    ) {
        RowsPage(scroll) {
            if (page == null) {
                item("page") {
                    if (state.handedIn != null) {
                        HandedIn { actions.go(WorkPlace.Main.OUTBOX) }
                    } else {
                        WhenHere(state.page, actions.retry) {}
                    }
                }
                return@RowsPage
            }
            stale(state.page, actions.retry)
            howFar(page, speaker, speaker.recordLine(page.record, state.sending, now))
            if (state.problem != null) {
                // The app goes on by itself only with what waits, not with what needs the person.
                val triesAgain = page.record.stage == Stage.WAITING
                part("problem") { DsNotice(errorWords(state.problem, triesAgain), tone = Tone.ERROR) }
            }
            if (page.choices.isNotEmpty()) choices(page.choices) { asked = it }
            told(page, actions.go)
            part("facts", below = DsTokens.space8) { Facts(facts(page)) }
            rows(waysOn(page), { it.title.toString() }, BESIDE_SIGN) { way ->
                DsRow(words(way.title), icon = way.icon, onClick = { actions.go(way.to) })
            }
        }
    }
    asked?.let { SendAsQuestion(it, { asked = null }) { actions.sendAs(it.form) } }
}

/** Nobody may think that it was lost, and fill it in again. */
@Composable
private fun HandedIn(onGo: () -> Unit) = DsEmpty(
    words(R.string.collect_handed_in),
    Modifier
        .pageWidth()
        .padding(horizontal = DsTokens.spacePage)
        .semantics { liveRegion = LiveRegionMode.Polite },
    text = words(R.string.collect_handed_in_text),
    icon = DsIcons.CloudDone,
    action = words(R.string.collect_handed_in_back),
    onAction = onGo
)

private fun LazyListScope.howFar(page: RecordPage, speaker: Context, line: RecordLine) {
    val record = page.record
    part("state") {
        val (state, text) = when {
            record.stage != Stage.SENT -> Standing(line.state, line.text)

            // The person has done what the office asked for; the correction says how that goes on.
            page.corrected -> Standing(RecordState.SENT, words(R.string.collect_corrected_short))

            else -> speaker.reviewLine(record.review)
        }
        DsStatus(state, text = text, filled = true)
    }
    when (record.stage) {
        Stage.SENT -> if (line.note.isNotEmpty()) part("way") { Text(line.note, style = DsType.body) }

        // Where another project can be chosen, the choice itself says what is wrong and what to do.
        Stage.ATTENTION -> if (page.choices.isEmpty()) part("why") { DsNotice(line.note, tone = Tone.ERROR) }

        Stage.WAITING -> {
            val why = if (record.onTheWay) "" else speaker.reasonWords(record.reason, waiting = true)
            if (line.share != null || why.isNotEmpty()) {
                part("way") {
                    if (line.share != null) {
                        DsProgress(words(R.string.collect_arrived), line.share, amount = speaker.arrived(record))
                    }
                    if (why.isNotEmpty()) Text(why, style = DsType.body)
                }
            }
        }
    }
}

/** What the office and the server have to say about it. */
private fun LazyListScope.told(page: RecordPage, onGo: (WorkPlace) -> Unit) {
    if (page.note.isNotEmpty()) {
        part("note") {
            DsNotice(
                page.note,
                tone = if (page.asks) Tone.WARNING else Tone.INFO,
                heading = words(if (page.asks) R.string.collect_office_asks else R.string.collect_office_wrote),
                icon = DsIcons.Flag
            )
        }
    }
    if (page.correction?.finished == true) {
        part("corrected") {
            DsNotice(
                words(R.string.collect_corrected_text),
                heading = words(R.string.collect_corrected),
                action = words(R.string.collect_correction_see),
                onAction = { onGo(WorkPlace.Record(page.correction.record)) }
            )
        }
    }
    if (page.elsewhere) {
        part("elsewhere") {
            DsNotice(
                words(R.string.collect_newer_elsewhere_text),
                heading = words(R.string.collect_newer_elsewhere)
            )
        }
    }
    if (page.gone) {
        part("gone") {
            DsNotice(words(R.string.collect_gone_text), tone = Tone.WARNING, heading = words(R.string.collect_gone))
        }
    }
}

private fun LazyListScope.choices(choices: List<FormChoice>, onChoose: (FormChoice) -> Unit) {
    part("send as", below = DsTokens.space4) {
        DsHeading(words(R.string.collect_send_as))
        Text(words(R.string.collect_send_as_text), style = DsType.body)
    }
    rows(choices, { "as ${it.form}" }, BESIDE_SIGN) { choice ->
        val version = words(R.string.collect_form_version, "version" to formats().digits(choice.version))
        DsRow(
            choice.project.ifEmpty { choice.name },
            supporting = "${choice.name} · $version",
            icon = DsIcons.Description,
            onClick = { onChoose(choice) }
        )
    }
    part("after send as") {}
}

@Composable
private fun SendAsQuestion(choice: FormChoice, onAway: () -> Unit, onSend: () -> Unit) = DsDialog(
    words(R.string.collect_send_as_ask, "form" to choice.name, "project" to choice.project),
    words(R.string.collect_send_as_yes),
    onConfirm = {
        onAway()
        onSend()
    },
    onDismiss = onAway,
    text = words(R.string.collect_send_as_ask_text)
)

@Composable
private fun facts(page: RecordPage): List<Pair<String, String>> {
    val formats = formats()
    val record = page.record
    return buildList {
        if (page.isCorrection) add(words(R.string.collect_kind) to words(R.string.collect_kind_correction))
        add(words(R.string.collect_finished_at) to formats.dateTime(record.finishedAt, DateStyle.SHORT))
        if (record.sentAt > 0) {
            add(words(R.string.collect_sent_at) to formats.dateTime(record.sentAt, DateStyle.SHORT))
        }
        if (page.files > 0) add(words(R.string.collect_files) to formats.number(page.files))
        if (page.endToEnd) add(words(R.string.collect_encryption) to words(R.string.collect_encryption_e2ee))
        if (page.listsWaiting) add(words(R.string.collect_lists) to words(R.string.collect_lists_waiting))
    }
}

private class Way(val title: Int, val icon: DsIcon, val to: WorkPlace)

private fun waysOn(page: RecordPage) = listOfNotNull(
    Way(R.string.collect_answers, DsIcons.ListAlt, WorkPlace.Answers(page.record.id)),
    page.corrects?.let { Way(R.string.android_record_before, DsIcons.History, WorkPlace.Record(it)) },
    Way(R.string.collect_keys_see, DsIcons.Key, WorkPlace.Keys(page.form)).takeIf { page.hasKeysToSee }
)

private fun RecordPage.hasActions() = record.stage == Stage.ATTENTION || mayCorrect || correction?.finished == false

@Composable
private fun Foot(page: RecordPage, busy: Boolean, actions: RecordActions) = DsActionArea {
    val begun = page.correction?.takeIf { !it.finished }
    if (begun != null) {
        // It goes on; it is not begun twice.
        DsButton(
            words(R.string.collect_correct_go_on),
            { actions.go(WorkPlace.Draft(begun.record)) },
            kind = ButtonKind.FILLED,
            icon = DsIcons.EditNote
        )
    } else if (page.mayCorrect) {
        DsButton(
            words(R.string.collect_correct),
            { actions.go(WorkPlace.Correction(page.record.id)) },
            kind = if (page.asks) ButtonKind.FILLED else ButtonKind.OUTLINED,
            icon = DsIcons.EditNote
        )
    }
    if (page.record.stage == Stage.ATTENTION) {
        DsButton(
            words(R.string.collect_send_again),
            actions.sendAgain,
            // Where its form is in another project now, choosing that project is what helps.
            kind = if (page.choices.isEmpty()) ButtonKind.FILLED else ButtonKind.OUTLINED,
            icon = DsIcons.Send,
            busy = busy
        )
    }
}
