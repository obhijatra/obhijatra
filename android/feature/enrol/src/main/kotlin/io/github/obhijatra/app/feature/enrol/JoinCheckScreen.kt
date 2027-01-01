// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.text.font.FontFamily
import io.github.obhijatra.app.capture.LocalCaptureLook
import io.github.obhijatra.app.capture.permission.PermissionGate
import io.github.obhijatra.app.capture.permission.PermissionReason
import io.github.obhijatra.app.core.designsystem.ButtonKind
import io.github.obhijatra.app.core.designsystem.Ds
import io.github.obhijatra.app.core.designsystem.DsActionArea
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsCard
import io.github.obhijatra.app.core.designsystem.DsHeading
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.DsProgress
import io.github.obhijatra.app.core.designsystem.DsShapes
import io.github.obhijatra.app.core.designsystem.DsType
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.errorWords
import io.github.obhijatra.app.core.strings.words

data class JoinCheckState(val step: Step, val stage: JoinStage)

sealed interface JoinStage {
    /**
     * The server is asked who it is. The code has not been sent.
     *
     * @property slow it takes longer than a person expects.
     */
    data class Asking(val address: String, val slow: Boolean = false) : JoinStage

    /** There was no answer, or none that a server of ours would give. [problem] is the code of the error. */
    data class Unanswered(val address: String, val problem: String) : JoinStage

    /**
     * The server has said who it is.
     *
     * @property fingerprint the twelve letters to compare when the address was typed; null when the code was scanned,
     * because then the app has compared them itself.
     * @property joining the code is on its way.
     * @property problem the code of the error of the last attempt.
     */
    data class Found(
        val name: String,
        val address: String,
        val fingerprint: String? = null,
        val joining: Boolean = false,
        val slow: Boolean = false,
        val problem: String? = null
    ) : JoinStage

    /**
     * The person has said that this is the right server, and it is one that this phone knows under the name [known].
     * But it has a key that nobody has announced, and only the office can say whether it is theirs. The code has not
     * been sent.
     */
    data class NewKey(val known: String) : JoinStage

    /** The person saw other letters than the administrator. */
    data object Different : JoinStage
}

interface JoinCheckActions {
    /** Forgets this server and its code: back to the choice between scanning and typing. */
    fun stop()

    fun askAgain()

    /** The person has compared the letters, or did not have to. */
    fun join()

    /** The office has said that its server has a new key. */
    fun trust()

    /** Does not wait for the answer any longer. The same code still works on this phone. */
    fun stopWaiting()

    fun different()
}

/** The last look before the code is sent: which organisation is this, and is it really its server? */
@Composable
fun JoinCheckScreen(state: JoinCheckState, actions: JoinCheckActions) {
    when (val stage = state.stage) {
        is JoinStage.Asking -> StepPage(
            state.step,
            words(R.string.collect_join_asking),
            actions::stop,
            { DsActionArea { DsButton(words(R.string.common_cancel), actions::stop) } }
        ) { Waiting(stage.address, stage.slow) }

        is JoinStage.Unanswered -> StepPage(
            state.step,
            words(R.string.collect_join_failed),
            actions::stop,
            {
                DsActionArea {
                    if (stage.problem == "wrong_site") {
                        // The words say not to go on, and the same address would only give the same answer.
                        DsButton(words(R.string.common_back), actions::stop, kind = ButtonKind.FILLED)
                    } else {
                        DsButton(words(R.string.common_back), actions::stop)
                        TryAgain(stage.problem, actions::askAgain)
                    }
                }
            }
        ) {
            Text(stage.address, color = Ds.colours.muted)
            Problem(stage.problem, actions::askAgain)
        }

        is JoinStage.Found -> when {
            stage.joining -> Joining(state.step, stage, actions)
            stage.problem != null -> Failed(state.step, stage, stage.problem, actions)
            else -> RightServer(state.step, stage, actions)
        }

        is JoinStage.NewKey -> NewKey(state.step, stage, actions)

        JoinStage.Different -> StepPage(
            state.step,
            words(R.string.collect_different),
            actions::stop,
            { DsActionArea { DsButton(words(R.string.common_back), actions::stop, kind = ButtonKind.FILLED) } }
        ) { DsNotice(words(R.string.collect_different_text), tone = Tone.ERROR) }
    }
}

@Composable
private fun RightServer(step: Step, stage: JoinStage.Found, actions: JoinCheckActions) {
    val compares = stage.fingerprint != null
    StepPage(
        step,
        words(R.string.collect_join_check),
        actions::stop,
        {
            DsActionArea {
                if (compares) {
                    DsButton(words(R.string.collect_compare_no), actions::different)
                } else {
                    DsButton(words(R.string.common_cancel), actions::stop)
                }
                val yes = if (compares) R.string.collect_compare_yes else R.string.collect_join_now
                DsButton(words(yes), actions::join, kind = ButtonKind.FILLED)
            }
        }
    ) {
        if (stage.fingerprint == null) {
            Text(words(R.string.collect_join_found))
            Site(stage)
        } else {
            // The letters stand as high as can be: nobody should say that they are the same without having seen them.
            Site(stage)
            DsHeading(words(R.string.collect_compare))
            Fingerprint(stage.fingerprint)
            Text(words(R.string.collect_compare_text))
        }
    }
}

/**
 * Nobody here can know the answer, so the page says whom to ask, and the strong button is the one that does nothing.
 */
@Composable
private fun NewKey(step: Step, stage: JoinStage.NewKey, actions: JoinCheckActions) = StepPage(
    step,
    words(R.string.android_join_new_key),
    actions::stop,
    {
        DsActionArea {
            DsButton(words(R.string.android_join_new_key_yes), actions::trust)
            DsButton(words(R.string.android_join_new_key_no), actions::stop, kind = ButtonKind.FILLED)
        }
    }
) {
    // What to do comes first: on a small phone with large letters nothing else is in sight.
    Text(words(R.string.android_join_new_key_ask))
    Text(words(R.string.android_join_new_key_text, "site" to stage.known))
    DsNotice(words(R.string.android_join_new_key_risk), tone = Tone.WARNING)
}

/** The question is answered, so it is not asked any longer: what counts now is that something happens. */
@Composable
private fun Joining(step: Step, stage: JoinStage.Found, actions: JoinCheckActions) = StepPage(
    step,
    words(R.string.android_join_joining),
    actions::stopWaiting,
    { DsActionArea { DsButton(words(R.string.common_cancel), actions::stopWaiting) } }
) {
    Site(stage)
    Waiting(words(R.string.collect_join_asking), stage.slow)
}

/** What went wrong comes first; on a small phone it would be out of sight below the rest. */
@Composable
private fun Failed(step: Step, stage: JoinStage.Found, problem: String, actions: JoinCheckActions) = StepPage(
    step,
    words(R.string.collect_join_failed),
    actions::stop,
    {
        DsActionArea {
            when (problem) {
                // With these the same code cannot succeed, so trying again would only waste time.
                "code_invalid" -> DsButton(words(R.string.collect_enter_code), actions::stop, kind = ButtonKind.FILLED)

                "wrong_site" -> DsButton(words(R.string.common_back), actions::stop, kind = ButtonKind.FILLED)

                else -> {
                    DsButton(words(R.string.common_cancel), actions::stop)
                    TryAgain(problem, actions::join)
                }
            }
        }
    }
) {
    Problem(problem, actions::join)
    Site(stage)
}

/** Android keeps the app from the server, because both are in the same network. The person can allow it. */
private const val NETWORK_CLOSED = "local_network_closed"

/** What went wrong. Where Android has to be asked for something, that is done here, and then it goes on by itself. */
@Composable
private fun Problem(code: String, onSolved: () -> Unit) {
    if (code != NETWORK_CLOSED) return DsNotice(errorWords(code, triesAgain = false), tone = Tone.ERROR)
    val goOn by rememberUpdatedState(onSolved)
    CompositionLocalProvider(LocalCaptureLook provides EnrolCaptureLook) {
        PermissionGate(PermissionReason.ReachServer) { LaunchedEffect(Unit) { goOn() } }
    }
}

/** The strong button, unless the page itself has one that comes first. */
@Composable
private fun TryAgain(problem: String, onClick: () -> Unit) = DsButton(
    words(R.string.common_try_again),
    onClick,
    kind = if (problem == NETWORK_CLOSED) ButtonKind.TONAL else ButtonKind.FILLED
)

@Composable
private fun Site(stage: JoinStage.Found) = DsCard {
    Column {
        Text(stage.name, style = DsType.title)
        Text(stage.address, color = Ds.colours.muted)
    }
}

/** How far it has come nobody can say: it is one short question. What can be said is that it goes on, and slowly. */
@Composable
private fun ColumnScope.Waiting(what: String, slow: Boolean) {
    DsProgress(what, null)
    if (slow) DsNotice(words(R.string.android_join_slow))
}

/** Letters to compare one by one: in groups of four, in a script that tells l, I and 1 apart. */
@Composable
private fun Fingerprint(letters: String) {
    val spelled = letters.toList().joinToString(" ")
    FlowRow(
        Modifier.fillMaxWidth()
            .clearAndSetSemantics { contentDescription = spelled }
            .background(Ds.colours.raised, DsShapes.m)
            .padding(DsTokens.space16),
        horizontalArrangement = Arrangement.spacedBy(DsTokens.space24),
        verticalArrangement = Arrangement.spacedBy(DsTokens.space8)
    ) {
        for (group in letters.chunked(4)) Text(group, style = DsType.headlineL.copy(fontFamily = FontFamily.Monospace))
    }
}
