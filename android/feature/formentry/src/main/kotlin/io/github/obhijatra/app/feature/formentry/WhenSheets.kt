// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import android.icu.text.DateFormatSymbols
import androidx.annotation.StringRes
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.retain.retain
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.layout.layout
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.getOrNull
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Dp
import io.github.obhijatra.app.core.designsystem.ButtonKind
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsHeading
import io.github.obhijatra.app.core.designsystem.DsIconButton
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsLabel
import io.github.obhijatra.app.core.designsystem.DsOption
import io.github.obhijatra.app.core.designsystem.DsSheet
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.DateStyle
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words
import java.time.LocalDate
import java.time.LocalTime
import java.time.YearMonth
import java.util.Locale

/** A box that opens a list or a grid of [items]. The first item is number 1. */
@Composable
internal fun PickSheet(
    label: String,
    items: List<String>,
    chosen: Int?,
    isGrid: Boolean = false,
    onChoose: (Int) -> Unit
) {
    var isOpen by rememberSaveable { mutableStateOf(false) }
    Column(verticalArrangement = Arrangement.spacedBy(DsTokens.space8)) {
        DsLabel(label)
        PickBox(label, chosen?.let { items.getOrNull(it - 1) }, { isOpen = true })
    }
    if (!isOpen) return

    fun choose(at: Int) {
        isOpen = false
        onChoose(at + 1)
    }
    DsSheet(label, { isOpen = false }) {
        if (isGrid) {
            ChoiceGrid(items, chosen?.minus(1), ::choose)
        } else {
            Column(Modifier.selectableGroup(), verticalArrangement = Arrangement.spacedBy(DsTokens.space8)) {
                items.forEachIndexed { i, item -> DsOption(item, i + 1 == chosen, { choose(i) }) }
            }
        }
    }
}

/** A month to choose a day from; on small screens and with large letters the day, the month and the year apart. */
@Composable
internal fun DateSheet(chosen: LocalDate?, title: String, onDismiss: () -> Unit, onChoose: (LocalDate) -> Unit) {
    val shown = chosen ?: LocalDate.now()
    // Not saved: these are parts of an answer, and Android would keep them outside the store.
    var year by retain { mutableIntStateOf(shown.year) }
    var month by retain { mutableIntStateOf(shown.monthValue) }

    fun step(months: Long) = YearMonth.of(year, month).plusMonths(months).let {
        year = it.year.coerceIn(1, 9999)
        month = it.monthValue
    }
    DsSheet(words(R.string.common_date_choose), onDismiss) {
        val formats = formats()
        val first = LocalDate.of(year, month, 1)
        Stepper(formats.digits("$year"), R.string.common_year, { step(-12) }, { step(12) })
        Stepper(
            formats.date(first, DateStyle.MONTH),
            R.string.common_month,
            { step(-1) },
            { step(1) },
            words(R.string.common_month_previous),
            words(R.string.common_month_next)
        )
        MonthGrid(first, chosen, onChoose)
    }
}

/** "‹ 2026 ›" */
@Composable
private fun Stepper(
    text: String,
    @StringRes what: Int,
    onBack: () -> Unit,
    onForward: () -> Unit,
    back: String = "${words(what)}: ${words(R.string.fill_one_less)}",
    forward: String = "${words(what)}: ${words(R.string.fill_one_more)}"
) = Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
    DsIconButton(DsIcons.ChevronLeft, back, onBack)
    Text(
        text,
        Modifier.weight(1f).semantics { liveRegion = LiveRegionMode.Polite },
        style = DsType.titleS,
        textAlign = TextAlign.Center
    )
    DsIconButton(DsIcons.ChevronRight, forward, onForward)
}

/** Seven columns need more room than the margins of a sheet leave on most phones. */
@Composable
private fun MonthGrid(first: LocalDate, chosen: LocalDate?, onChoose: (LocalDate) -> Unit) {
    val formats = formats()
    val days = List(first.lengthOfMonth()) { first.plusDays(it.toLong()) }
    BoxWithConstraints(Modifier.wider(DsTokens.space16)) {
        val hasRoom = maxWidth / 7 >= DsTokens.sizeTargetMin && LocalDensity.current.fontScale <= LARGEST
        if (!hasRoom) {
            val at = days.indexOf(chosen).takeIf { it >= 0 }
            ChoiceGrid(
                days.map { formats.digits("${it.dayOfMonth}") },
                at,
                { onChoose(days[it]) },
                Modifier.padding(horizontal = DsTokens.space16)
            ) { formats.date(days[it], DateStyle.FULL) }
            return@BoxWithConstraints
        }
        val today = LocalDate.now()
        // Weeks begin on Sunday, as on calendars in Bangladesh.
        val before = first.dayOfWeek.value % 7
        Column(Modifier.selectableGroup()) {
            WeekNames()
            (List<LocalDate?>(before) { null } + days).chunked(7).forEach { week ->
                Row {
                    week.forEach { day ->
                        if (day == null) {
                            Spacer(Modifier.weight(1f))
                        } else {
                            val said = formats.date(day, DateStyle.FULL)
                            val text = formats.digits("${day.dayOfMonth}")
                            Cell(text, day == chosen, said, Modifier.weight(1f), day == today) { onChoose(day) }
                        }
                    }
                    repeat(7 - week.size) { Spacer(Modifier.weight(1f)) }
                }
            }
        }
    }
}

private const val LARGEST = 1.5f

/** The names of the days, which each day also says for itself. */
@Composable
private fun WeekNames() {
    val locale = LocalConfiguration.current.locales[0]
    val names = remember(locale) {
        val symbols = DateFormatSymbols.getInstance(locale)
        symbols.getWeekdays(DateFormatSymbols.STANDALONE, DateFormatSymbols.NARROW).drop(1)
    }
    Row(Modifier.clearAndSetSemantics { }) {
        names.forEach {
            Text(
                it,
                Modifier.weight(1f),
                color = Ds.colours.muted,
                style = DsType.caption,
                textAlign = TextAlign.Center
            )
        }
    }
}

/** Reaches into the margins at both sides by [by]. */
private fun Modifier.wider(by: Dp) = layout { measurable, constraints ->
    val more = by.roundToPx() * 2
    val placed = measurable.measure(constraints.copy(maxWidth = constraints.maxWidth + more, minWidth = 0))
    layout(constraints.maxWidth, placed.height) { placed.place(-more / 2, 0) }
}

/** Hours, then minutes in steps of five; any other time is quicker to type. */
@Composable
internal fun TimeSheet(chosen: LocalTime?, onDismiss: () -> Unit, onChoose: (LocalTime) -> Unit) {
    val formats = formats()
    // Not saved, as in DateSheet.
    var hour by retain { mutableStateOf(chosen?.hour) }
    var minute by retain { mutableStateOf(chosen?.minute) }

    fun two(n: Int) = formats.digits("%02d".format(Locale.ROOT, n))
    DsSheet(
        words(R.string.fill_time_choose),
        onDismiss,
        actions = {
            DsButton(
                words(R.string.common_done),
                { hour?.let { onChoose(LocalTime.of(it, minute ?: 0)) } },
                kind = ButtonKind.FILLED,
                enabled = hour != null
            )
        }
    ) {
        DsHeading(words(R.string.android_time_hour))
        ChoiceGrid(List(24, ::two), hour, { hour = it })
        DsHeading(words(R.string.android_time_minute))
        ChoiceGrid(List(12) { two(it * 5) }, minute?.takeIf { it % 5 == 0 }?.div(5), { minute = it * 5 })
        Example(words(R.string.android_time_other_minutes))
    }
}
