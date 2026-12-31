// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import androidx.annotation.StringRes
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.keepScreenOn
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.KeyboardType
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.obhijatra.app.capture.LocalCaptureLook
import io.github.obhijatra.app.capture.permission.PermissionGate
import io.github.obhijatra.app.capture.permission.PermissionReason
import io.github.obhijatra.app.capture.place.Fix
import io.github.obhijatra.app.capture.place.LocationSwitchedOff
import io.github.obhijatra.app.capture.place.PlaceState
import io.github.obhijatra.app.core.designsystem.ButtonKind
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsCard
import io.github.obhijatra.app.core.designsystem.DsIcon
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsSpinner
import io.github.obhijatra.app.core.designsystem.DsStatus
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.Formats
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.engine.api.Answer
import io.github.obhijatra.app.engine.api.GeoPoint
import io.github.obhijatra.app.engine.api.QuestionNode
import java.math.BigDecimal
import java.math.RoundingMode
import kotlin.math.roundToInt

/** Exact enough to stop waiting, as in ODK Collect; 0 means that only the person decides. */
private const val ENOUGH = 5.0
private const val TOO_POOR = 100.0

internal enum class PlaceQuality(@param:StringRes val words: Int, val tone: Tone, val icon: DsIcon) {
    GOOD(R.string.fill_accuracy_good, Tone.SUCCESS, DsIcons.CheckCircle),
    FAIR(R.string.fill_accuracy_fair, Tone.INFO, DsIcons.Info),
    POOR(R.string.fill_accuracy_poor, Tone.WARNING, DsIcons.Warning);

    companion object {
        fun of(metres: Double) = when {
            metres <= 10 -> GOOD
            metres <= 30 -> FAIR
            else -> POOR
        }
    }
}

/** A made-up place, from an app that pretends, counts as one without accuracy unless the form allows it. */
internal fun pointOf(fix: Fix, allowsMock: Boolean): GeoPoint = GeoPoint(
    rounded(fix.latitude, 7),
    rounded(fix.longitude, 7),
    fix.altitude?.let { rounded(it, 1) },
    if (fix.mock && !allowsMock) 0.0 else fix.accuracy?.let { rounded(it, 1) }
)

private fun rounded(value: Double, decimals: Int): Double =
    BigDecimal.valueOf(value).setScale(decimals, RoundingMode.HALF_UP).toDouble()

/** One place: from the phone, waiting until it is exact enough, or typed. */
@Composable
internal fun PlaceControl(asked: Asked) {
    val question = asked.question
    val answers = asked.form.answers
    val field = asked.typed(
        { answer -> (answer as? Answer.Place)?.point?.let(formats::typedPlace) ?: listOf("", "") },
        { (first, second) -> readPlace(first, second) }
    )
    var isLooking by rememberSaveable { mutableStateOf(false) }
    // What was typed before must be seen when someone comes back to put it right.
    var isTyping by rememberSaveable { mutableStateOf(answers.unread(question.id) != null) }
    val point = (asked.answer as? Answer.Place)?.point
    FaultLine(asked)
    if (question.appearance.map != null) Example(words(R.string.android_question_map_not_yet))
    when {
        isLooking -> CompositionLocalProvider(LocalCaptureLook provides FormCaptureLook) {
            PermissionGate(
                PermissionReason.RecordPlace,
                otherWay = { DsButton(words(R.string.common_cancel), { isLooking = false }) }
            ) {
                Looking(question) {
                    isLooking = false
                    asked.give(Answer.Place(it), isNews = true)
                }
            }
        }

        point != null -> PlaceCard(point, question.settings.unacceptableAccuracyThreshold ?: TOO_POOR)
    }
    if (!isLooking) {
        DsButton(
            words(if (point == null) R.string.fill_place_use else R.string.fill_place_again),
            {
                answers.touch(question.id)
                isLooking = true
            },
            kind = if (point == null) ButtonKind.TONAL else ButtonKind.OUTLINED,
            icon = DsIcons.MyLocation,
            wide = point == null
        )
        if (!isTyping) QuietButton(words(R.string.fill_place_type), { isTyping = true })
    }
    if (isTyping) {
        val keys = KeyboardOptions(keyboardType = KeyboardType.Decimal, autoCorrectEnabled = false)
        val latitude = words(R.string.fill_latitude)
        val longitude = words(R.string.fill_longitude)
        TypedBox(asked, field, label = latitude, hint = words(R.string.fill_latitude_hint), keyboard = keys)
        TypedBox(asked, field, Modifier, 1, longitude, words(R.string.fill_longitude_hint), keys)
    }
}

/** With every digit that was recorded: rounding would move the place. */
private fun Formats.typedPlace(point: GeoPoint): List<String> =
    listOf(point.latitude, point.longitude).map { digits(plainNumber(it)) }

/** Waits for a place that is exact enough. The person can take what there is at any time. */
@Composable
private fun Looking(question: QuestionNode, onTake: (GeoPoint) -> Unit) {
    val context = LocalContext.current
    val phone = LocalPhone.current
    val settings = question.settings
    val enough = settings.accuracyThreshold ?: ENOUGH
    val state by remember(phone, context) { phone.places(context) }.collectAsStateWithLifecycle(PlaceState.Searching)
    val point = (state as? PlaceState.Found)?.let { pointOf(it.fix, settings.allowMockAccuracy) }
    val take by rememberUpdatedState(onTake)
    LaunchedEffect(point) {
        val accuracy = point?.accuracy ?: return@LaunchedEffect
        if (enough > 0 && accuracy <= enough) take(point)
    }
    when (state) {
        PlaceState.SwitchedOff -> LocationSwitchedOff()

        PlaceState.NotAllowed, PlaceState.OnlyApproximate, PlaceState.NotPossible ->
            DsNotice(words(R.string.fill_place_failed), tone = Tone.WARNING)

        PlaceState.Searching, is PlaceState.Found -> DsCard(Modifier.keepScreenOn()) {
            Row(
                horizontalArrangement = Arrangement.spacedBy(DsTokens.space12),
                verticalAlignment = Alignment.CenterVertically
            ) {
                DsSpinner()
                Text(
                    words(if (point == null) R.string.fill_place_looking else R.string.fill_place_better),
                    Modifier.weight(1f).semantics { liveRegion = LiveRegionMode.Polite },
                    style = DsType.label
                )
            }
            point?.accuracy?.let { Accuracy(it) }
            if (enough > 0) Example(words(R.string.fill_place_enough, "n" to enough))
            if (point != null) {
                DsButton(words(R.string.fill_place_use_now), { onTake(point) }, kind = ButtonKind.TONAL, wide = true)
            }
        }
    }
}

/** How exact a place is: as a number, a word and a sign, never by colour alone. */
@Composable
internal fun Accuracy(metres: Double) {
    val quality = PlaceQuality.of(metres)
    FlowRow(
        horizontalArrangement = Arrangement.spacedBy(DsTokens.space12),
        itemVerticalAlignment = Alignment.CenterVertically
    ) {
        Text(words(R.string.fill_accuracy, "n" to metres.roundToInt()), style = DsType.titleS)
        DsStatus(words(quality.words), tone = quality.tone, icon = quality.icon)
    }
}

/** A place that has been recorded. */
@Composable
internal fun PlaceCard(point: GeoPoint, tooPoor: Double = Double.MAX_VALUE) {
    val formats = formats()
    val accuracy = point.accuracy
    DsCard {
        DsStatus(
            words(R.string.fill_place_recorded),
            tone = Tone.SUCCESS,
            icon = DsIcons.CheckCircle,
            filled = true
        )
        if (accuracy != null && accuracy > 0) Accuracy(accuracy)
        Column {
            Line(words(R.string.fill_latitude), formats.degrees(point.latitude))
            Line(words(R.string.fill_longitude), formats.degrees(point.longitude))
            point.altitude?.let {
                Line(words(R.string.fill_altitude), words(R.string.android_place_height, "n" to it.roundToInt()))
            }
        }
    }
    if (accuracy != null && accuracy > tooPoor) DsNotice(words(R.string.fill_place_poor), tone = Tone.WARNING)
}

@Composable
private fun Line(name: String, value: String) = FlowRow(
    Modifier.semantics(mergeDescendants = true) { },
    horizontalArrangement = Arrangement.spacedBy(DsTokens.space12)
) {
    Text(name, color = Ds.colours.muted, style = DsType.body)
    Text(value, style = DsType.body.copy(fontWeight = DsTokens.weightStrong))
}
