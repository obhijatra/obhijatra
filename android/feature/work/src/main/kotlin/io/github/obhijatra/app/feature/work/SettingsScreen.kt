// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.core.designsystem.Appearance
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsHeading
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsRow
import io.github.obhijatra.app.core.designsystem.DsScreen
import io.github.obhijatra.app.core.designsystem.DsSwitch
import io.github.obhijatra.app.core.designsystem.DsTopBar
import io.github.obhijatra.app.core.designsystem.Leave
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.designsystem.ownName
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.Language
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.errorWords
import io.github.obhijatra.app.core.strings.formats
import io.github.obhijatra.app.core.strings.words

/**
 * @property language the one on screen.
 * @property swipe swiping goes from question to question.
 * @property wifiForced the organisation has decided that large files wait for Wi-Fi.
 * @property lockAfterMinutes without use, by the rules of the organisation.
 * @property usedBytes how much the app keeps on this phone, and [freeBytes] how much room is left; null while
 * nobody knows.
 * @property problem the code of what went wrong when a setting was to be kept or read, or null.
 */
@Immutable
data class SettingsState(
    val language: Language,
    val banglaDigits: Boolean = true,
    val appearance: Appearance = Appearance(),
    val swipe: Boolean = false,
    val wifiOnly: Boolean = false,
    val wifiForced: Boolean = false,
    val lockAfterMinutes: Int = 15,
    val usedBytes: Long? = null,
    val freeBytes: Long? = null,
    val problem: String? = null
)

/** Every change takes effect at once. */
class SettingsActions(
    val go: (WorkPlace) -> Unit = {},
    val back: () -> Unit = {},
    val language: (Language) -> Unit = {},
    val banglaDigits: (Boolean) -> Unit = {},
    val appearance: (Appearance) -> Unit = {},
    val swipe: (Boolean) -> Unit = {},
    val wifiOnly: (Boolean) -> Unit = {}
)

private enum class Choosing { LANGUAGE, COLOURS, TEXT_SIZE }

@Composable
fun SettingsScreen(state: SettingsState, actions: SettingsActions) {
    val scroll = rememberLazyListState()
    var choosing by rememberSaveable { mutableStateOf<Choosing?>(null) }
    UpFor(state.problem, scroll)
    SubScreen(words(R.string.collect_settings), actions.back, scroll) {
        RowsPage(scroll) {
            if (state.problem != null) {
                part("problem") { DsNotice(errorWords(state.problem, triesAgain = false), tone = Tone.ERROR) }
            }
            looks(state, actions) { choosing = it }
            section(R.string.collect_filling_in) {
                DsSwitch(
                    words(R.string.collect_swipe),
                    state.swipe,
                    actions.swipe,
                    supporting = words(R.string.collect_swipe_hint)
                )
            }
            section(R.string.collect_sending) {
                DsSwitch(
                    words(R.string.collect_wifi_only),
                    state.wifiOnly || state.wifiForced,
                    actions.wifiOnly,
                    supporting = words(
                        if (state.wifiForced) R.string.collect_wifi_forced else R.string.collect_wifi_hint
                    ),
                    enabled = !state.wifiForced
                )
            }
            section(R.string.collect_pin) {
                DsRow(
                    words(R.string.collect_pin_change),
                    supporting = words(R.string.collect_lock_after, "n" to state.lockAfterMinutes),
                    onClick = { actions.go(WorkPlace.ChangePin) }
                )
            }
            if (state.usedBytes != null || state.freeBytes != null) {
                section(R.string.collect_storage) { Room(state) { actions.go(WorkPlace.PhoneStorage) } }
            }
        }
    }
    when (choosing) {
        Choosing.LANGUAGE -> LanguageSheet(state.language, actions.language) { choosing = null }
        Choosing.COLOURS -> ColourSheet(state.appearance, actions.appearance) { choosing = null }
        Choosing.TEXT_SIZE -> TextSizeSheet(state.appearance, actions.appearance) { choosing = null }
        null -> Unit
    }
}

private fun LazyListScope.section(heading: Int, content: @Composable () -> Unit) {
    part("heading $heading", below = 0.dp, above = DsTokens.space16) { DsHeading(words(heading)) }
    item("section $heading") { Column(Modifier.pageWidth()) { content() } }
}

private fun LazyListScope.looks(state: SettingsState, actions: SettingsActions, onChoose: (Choosing) -> Unit) {
    part("heading looks", below = 0.dp) { DsHeading(words(R.string.collect_language_and_looks)) }
    item("looks") {
        Column(Modifier.pageWidth()) {
            DsRow(
                words(R.string.common_language),
                supporting = words(state.language.ownName),
                onClick = { onChoose(Choosing.LANGUAGE) }
            )
            if (state.language == Language.BANGLA) {
                DsSwitch(words(R.string.common_digits_bengali), state.banglaDigits, actions.banglaDigits)
            }
            DsRow(
                words(R.string.common_theme),
                supporting = words(colourWords(state.appearance.dark)),
                onClick = { onChoose(Choosing.COLOURS) }
            )
            DsRow(
                words(R.string.common_text_size),
                supporting = formats().percent(state.appearance.textPercent / 100.0),
                onClick = { onChoose(Choosing.TEXT_SIZE) }
            )
            DsSwitch(
                words(R.string.common_high_visibility),
                // The phone may ask for it where the person has not decided.
                Ds.colours.highVisibility,
                { actions.appearance(state.appearance.copy(highVisibility = it)) },
                supporting = words(R.string.common_high_visibility_hint)
            )
        }
    }
}

@Composable
private fun Room(state: SettingsState, onOpen: () -> Unit) {
    val formats = formats()
    val parts = listOfNotNull(
        state.usedBytes?.let { words(R.string.collect_storage_used) to formats.bytes(it) },
        state.freeBytes?.let { words(R.string.collect_storage_free) to formats.bytes(it) }
    )
    Facts(parts, Modifier.padding(horizontal = DsTokens.spacePage, vertical = DsTokens.space8))
    DsRow(words(R.string.android_phone_settings), onClick = onOpen)
}

internal fun colourWords(dark: Boolean?) = when (dark) {
    null -> R.string.common_theme_system
    false -> R.string.common_theme_light
    true -> R.string.common_theme_dark
}

/** The order in which the first screen and the locked one ask, too. */
internal val BANGLA_FIRST = listOf(Language.BANGLA, Language.ENGLISH)

/** Null follows the phone. */
internal val COLOURS = listOf(null, false, true)

@Composable
private fun LanguageSheet(chosen: Language, onChoose: (Language) -> Unit, onDone: () -> Unit) =
    ChoiceSheet(R.string.common_language, BANGLA_FIRST, chosen, { ownName(it) }, onChoose, onDone)

@Composable
private fun ColourSheet(now: Appearance, onChange: (Appearance) -> Unit, onDone: () -> Unit) = ChoiceSheet(
    R.string.common_theme,
    COLOURS,
    now.dark,
    { words(colourWords(it)) },
    { onChange(now.copy(dark = it)) },
    onDone
)

@Composable
private fun TextSizeSheet(now: Appearance, onChange: (Appearance) -> Unit, onDone: () -> Unit) = ChoiceSheet(
    R.string.common_text_size,
    Appearance.TEXT_SIZES,
    now.textPercent,
    { formats().percent(it / 100.0) },
    { onChange(now.copy(textPercent = it)) },
    onDone
)
