// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.fill

import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.obhijatra.app.core.designsystem.ButtonKind
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.errorWords
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.reasonWords
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.feature.formentry.AfterFinishing
import io.github.obhijatra.app.feature.formentry.FormFiller
import io.github.obhijatra.app.feature.formentry.FormNotOpen
import io.github.obhijatra.app.feature.formentry.FormOpening
import io.github.obhijatra.app.feature.formentry.WayOn
import io.github.obhijatra.app.feature.formentry.notYet
import io.github.obhijatra.app.feature.formentry.openingProblem
import io.github.obhijatra.app.feature.formentry.supportDetails
import io.github.obhijatra.app.feature.work.shown
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.vault.RecordSummary.State

/**
 * Filling in a form, over the whole screen: a new record, a draft or a correction.
 *
 * @param looks the settings for the size of the text and the colours, for the menu of the form.
 */
@Composable
fun FillScreen(holder: FillHolder, modifier: Modifier = Modifier, looks: (@Composable () -> Unit)? = null) {
    val stage by holder.stage.collectAsStateWithLifecycle()
    when (val now = stage) {
        FillStage.Opening -> FormOpening(words(R.string.collect_filling), holder::back, modifier)

        is FillStage.Refused -> {
            val holds by holder.holdsLargeFiles.collectAsStateWithLifecycle(false)
            val waits = (now.why as? Refusal.Told)?.largeMissing?.takeIf { it > 0 && holds }
            val why = if (waits == null) {
                now.why.inWords()
            } else {
                words(R.string.android_form_wifi_text, "size" to formats().bytes(waits))
            }
            FormNotOpen(
                words(R.string.collect_filling),
                words(R.string.collect_fill_failed),
                listOfNotNull(why, now.problem?.let { errorWords(it.key, triesAgain = false) }).joinToString("\n"),
                listOfNotNull(toForms(holder), if (waits == null) wayOn(holder, now) else overMobileData(holder, now)),
                holder::back,
                modifier,
                details = now.why.forSupport()
            )
        }

        is FillStage.Warned -> FormNotOpen(
            words(R.string.collect_filling),
            words(R.string.android_form_not_yet_heading),
            LocalContext.current.notYet(now.questions).orEmpty(),
            listOf(toForms(holder), WayOn(words(R.string.common_continue), onTake = holder::goOn)),
            holder::back,
            modifier,
            DsIcons.Info
        )

        is FillStage.Open -> FormFiller(
            now.form,
            modifier,
            title = now.name.shown(),
            subtitle = subtitleOf(now),
            afterFinishing = afterFinishing(holder, now),
            help = { Text(words(R.string.collect_help_drafts), style = DsType.body) },
            looks = looks,
            swipes = now.swipes
        )

        is FillStage.Finished -> Finished(holder, now, modifier)
    }
}

@Composable
internal fun Refusal.inWords(): String = when (this) {
    is Refusal.Told -> errorWords(code.key, triesAgain = false)
    is Refusal.Unreadable -> LocalContext.current.openingProblem(problem)
    is Refusal.NotYet -> LocalContext.current.notYet(questions).orEmpty()
}

internal fun Refusal.forSupport(): String? = (this as? Refusal.Unreadable)?.let { supportDetails(it.problem) }

@Composable
private fun toForms(holder: FillHolder) = WayOn(words(R.string.collect_to_forms), onTake = holder::toForms)

@Composable
private fun overMobileData(holder: FillHolder, refused: FillStage.Refused) =
    WayOn(words(R.string.android_mobile_fetch), refused.isBusy) { holder.fetch(overMobileData = true) }

/** What helps with this very reason; null where nothing does. */
@Composable
private fun wayOn(holder: FillHolder, refused: FillStage.Refused): WayOn? {
    val why = refused.why as? Refusal.Told ?: return null
    return when (why.code) {
        DeviceError.Code.KEYS_NOT_ACCEPTED ->
            WayOn(words(R.string.collect_keys_compare), onTake = holder::compareKeys)

        DeviceError.Code.UPDATE_NEEDED -> WayOn(words(R.string.collect_update_look), onTake = holder::newVersion)

        DeviceError.Code.FORM_NOT_READY ->
            WayOn(words(R.string.collect_look_now), refused.isBusy) { holder.fetch() }

        DeviceError.Code.FORM_CLOSED,
        DeviceError.Code.NOT_FOUND,
        DeviceError.Code.NOT_A_DRAFT,
        DeviceError.Code.EDIT_NOT_ALLOWED -> null

        else -> WayOn(words(R.string.common_try_again), onTake = holder::retry)
    }
}

/** Which record this is, and who can read it. */
@Composable
private fun subtitleOf(open: FillStage.Open): String? = listOfNotNull(
    open.form.recordName ?: open.title.ifEmpty { null },
    words(R.string.collect_form_e2ee).takeIf { open.isSealed }
).joinToString(" · ").ifEmpty { null }

/** What comes after a finished record that the person has not turned away from yet. */
@Composable
private fun whatComes(holder: FillHolder, isByHand: Boolean): String {
    val isOffline by holder.isOffline.collectAsStateWithLifecycle(false)
    return words(
        when {
            isByHand -> R.string.collect_finished_by_hand
            isOffline -> R.string.collect_finished_offline
            else -> R.string.collect_finished_text
        }
    )
}

private fun headingOf(isCorrection: Boolean) =
    if (isCorrection) R.string.collect_finished_correction else R.string.collect_finished

@Composable
private fun afterFinishing(holder: FillHolder, open: FillStage.Open) =
    AfterFinishing(words(headingOf(open.isCorrection)), whatComes(holder, open.isByHand)) {
        if (open.isCorrection) {
            DsButton(words(R.string.common_close), holder::back, kind = ButtonKind.FILLED)
        } else {
            DsButton(words(R.string.collect_to_forms), holder::toForms)
            DsButton(
                words(R.string.collect_fill_another),
                holder::another,
                kind = ButtonKind.FILLED,
                icon = DsIcons.Add
            )
        }
    }

/** The same after the app was locked or ended meanwhile, with what has become of the record since. */
@Composable
private fun Finished(holder: FillHolder, now: FillStage.Finished, modifier: Modifier) {
    val (heading, text) = when (now.record?.state) {
        null -> R.string.collect_handed_in to words(R.string.collect_handed_in_text)
        State.SENT -> R.string.collect_handed_in to ""
        State.ATTENTION -> R.string.collect_state_attention to reasonWords(now.record.reason, waiting = false)
        else -> headingOf(now.isCorrection) to whatComes(holder, now.isByHand)
    }
    FormNotOpen(
        now.name?.shown() ?: words(R.string.collect_filling),
        words(heading),
        listOfNotNull(now.record?.title, text).filter { it.isNotEmpty() }.joinToString("\n"),
        if (now.isCorrection) {
            listOf(WayOn(words(R.string.common_close), onTake = holder::back))
        } else {
            listOf(toForms(holder), WayOn(words(R.string.collect_fill_another), onTake = holder::another))
        },
        holder::back,
        modifier,
        if (now.record?.state == State.ATTENTION) DsIcons.Error else DsIcons.CheckCircle
    )
}
