// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.Immutable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.sp
import io.github.obhijatra.app.core.designsystem.ButtonKind
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsActionArea
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsHeading
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsShapes
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.errorWords
import io.github.obhijatra.app.core.strings.words

/**
 * The keys of a form that is encrypted end to end, each as its fingerprint: groups of letters, as whoever holds the
 * key sees them.
 *
 * @property accepted records are encrypted for these.
 * @property asked the server names these instead.
 * @property canAccept the server asks for something that the person can agree to.
 */
@Immutable
data class KeysPage(
    val form: FormName,
    val question: KeyQuestion,
    val accepted: List<String> = emptyList(),
    val asked: List<String> = emptyList(),
    val canAccept: Boolean = false
)

/** @property problem the code of what went wrong when the person accepted them, or null. */
@Immutable
data class KeysState(val page: Loaded<KeysPage> = Loaded.Soon, val busy: Boolean = false, val problem: String? = null)

class KeysActions(val back: () -> Unit = {}, val accept: () -> Unit = {}, val retry: () -> Unit = {})

/**
 * Who can read the records of a form that not even the server can. Whoever holds a key reads out its fingerprint,
 * and the person compares: a server that somebody has taken over could otherwise slip in a key of its own.
 */
@Composable
fun KeysScreen(state: KeysState, actions: KeysActions) {
    val scroll = rememberLazyListState()
    val page = state.page.orNull()
    var refused by rememberSaveable { mutableStateOf(false) }
    UpFor(state.problem ?: refused.takeIf { it }, scroll)
    SubScreen(
        words(R.string.collect_keys),
        actions.back,
        scroll,
        subtitle = page?.form?.shown(),
        actions = page?.takeIf { it.canAccept }?.let {
            {
                if (refused) {
                    // Whoever has seen that something is wrong is not invited to accept it all the same.
                    DsActionArea { DsButton(words(R.string.common_back), actions.back, kind = ButtonKind.FILLED) }
                } else {
                    YesOrNo(it.question, state.busy, { refused = true }, actions.accept)
                }
            }
        }
    ) {
        RowsPage(scroll) {
            if (page == null) {
                item("page") { WhenHere(state.page, actions.retry) {} }
                return@RowsPage
            }
            stale(state.page, actions.retry)
            // What the person has just learnt or done wrong comes first, where they look after pressing a button.
            if (refused) {
                part("refused") {
                    val opened = page.question == KeyQuestion.OPENED
                    DsNotice(
                        words(if (opened) R.string.android_keys_not_intended else R.string.collect_keys_different_text),
                        tone = Tone.WARNING,
                        heading = words(R.string.collect_different)
                    )
                }
            }
            if (state.problem != null) {
                part("problem") { DsNotice(errorWords(state.problem, triesAgain = false), tone = Tone.ERROR) }
            }
            // The letters stand as high as can be: nobody should say that they are the same without having seen them.
            val compares = page.asked.isNotEmpty()
            if (!compares) question(page, refused)
            keys(page, refused)
            if (compares) part("about") { About() }
        }
    }
}

private fun LazyListScope.question(page: KeysPage, refused: Boolean) {
    when (page.question) {
        KeyQuestion.OPENED -> if (!refused) {
            part("opened") {
                DsHeading(words(R.string.collect_keys_opened))
                Text(words(R.string.collect_keys_opened_text), style = DsType.body)
            }
        }

        KeyQuestion.NONE_LEFT -> part("none left") {
            val more = if (page.accepted.isEmpty()) R.string.collect_form_keys_none else R.string.collect_keys_none_text
            DsNotice(words(more), tone = Tone.WARNING, heading = words(R.string.collect_keys_none))
            About()
        }

        else -> part("about") { About() }
    }
}

@Composable
private fun About() = Text(words(R.string.collect_keys_intro), style = DsType.body)

private fun LazyListScope.keys(page: KeysPage, refused: Boolean) {
    val first = page.question == KeyQuestion.FIRST
    val opened = page.question == KeyQuestion.OPENED
    if (page.asked.isNotEmpty()) {
        part("asked") {
            DsHeading(words(if (first) R.string.collect_keys_first else R.string.collect_keys_new))
            if (!refused) Text(words(R.string.collect_keys_new_text), style = DsType.body)
            for (key in page.asked) Fingerprint(key)
        }
    }
    if (page.accepted.isNotEmpty() && !first) {
        part("accepted") {
            DsHeading(words(R.string.collect_keys_used))
            if (page.canAccept && !refused) {
                Quiet(words(if (opened) R.string.android_keys_until_opened else R.string.collect_keys_used_text))
            }
            for (key in page.accepted) Fingerprint(key)
        }
    }
}

/** In groups, because people compare them over the telephone. A screen reader spells them. */
@Composable
private fun Fingerprint(key: String) {
    val spelt = key.filter { it != ' ' }.toList().joinToString(" ")
    FlowRow(
        Modifier
            .fillMaxWidth()
            .background(Ds.colours.raised, DsShapes.m)
            .padding(DsTokens.space16)
            .clearAndSetSemantics { contentDescription = spelt },
        horizontalArrangement = Arrangement.spacedBy(DsTokens.space8)
    ) {
        for (group in key.split(' ')) {
            Text(group, style = DsType.title.copy(letterSpacing = 1.sp, fontWeight = FontWeight.Normal))
        }
    }
}

@Composable
private fun YesOrNo(question: KeyQuestion, busy: Boolean, onNo: () -> Unit, onYes: () -> Unit) = DsActionArea {
    val opened = question == KeyQuestion.OPENED
    DsButton(
        words(if (opened) R.string.collect_keys_opened_no else R.string.collect_compare_no),
        onNo,
        enabled = !busy
    )
    DsButton(
        words(if (opened) R.string.collect_keys_opened_yes else R.string.collect_compare_yes),
        onYes,
        kind = ButtonKind.FILLED,
        busy = busy
    )
}
