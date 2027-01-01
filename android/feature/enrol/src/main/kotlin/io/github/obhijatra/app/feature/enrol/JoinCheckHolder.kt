// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import androidx.compose.foundation.text.input.clearText
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.FoundSite
import io.github.obhijatra.app.sync.device.Session
import io.github.obhijatra.app.sync.device.sync.EnrolmentLink
import kotlin.time.Duration.Companion.milliseconds
import kotlin.time.TimeSource
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/**
 * After this time a person begins to wonder whether anything happens at all. Asking who a server is ends after eight
 * seconds without an answer, and sending the code after thirty.
 */
internal const val SLOW_AFTER_MS = 4_000L

/**
 * So long the question about a new key must have been on the screen before an answer to it counts. Its first button
 * stands where the one that leads to it stood, and nobody reads that in less time than a second tap takes.
 */
internal val READ_WITHIN = 700.milliseconds

/**
 * Fills [JoinCheckScreen]: asks the server of the link who it is, and sends it the code once the person has agreed. A
 * link that is opened meanwhile takes the place of the one before.
 */
class JoinCheckHolder(
    private val session: Session,
    private val joining: Joining,
    private val scope: CoroutineScope,
    private val host: EnrolHost,
    private val time: TimeSource.WithComparableMarks
) : JoinCheckActions {
    private val step = stepOf(1, session.now.value)
    private val stage = MutableStateFlow(known())
    val state: StateFlow<JoinCheckState> = stage.map { JoinCheckState(step, it) }
        .stateIn(scope, SharingStarted.Eagerly, JoinCheckState(step, stage.value))

    /** There is one question to a server at a time. */
    private var asking: Job? = null

    /** Since when the person has been able to see what is known of the server. */
    private var shown = time.markNow()

    init {
        scope.launch {
            joining.follow()
            // The app was closed meanwhile, or what somebody opened was no link.
            if (joining.link.value == null) host.go(EnrolDestination.Join)
            var before = joining.link.value
            joining.link.collect { link ->
                // The answer about the one before may have come at the very moment at which this one took its place.
                if (link != before) joining.forgetFound()
                before = link
                if (link != null) look(link)
            }
        }
    }

    /** What is known of the server of this link, or what has to be asked about it. */
    private fun known(): JoinStage = joining.question?.let { JoinStage.NewKey(it.knownAs) }
        ?: joining.found?.let(::found)
        ?: JoinStage.Asking(joining.link.value?.url.orEmpty())

    /** A link from a code holds the server's fingerprint, and the app compares it. Otherwise the person has to. */
    private fun found(site: FoundSite) = JoinStage.Found(
        name = site.name,
        address = site.url,
        fingerprint = site.fingerprint.takeIf { joining.link.value?.fingerprint.isNullOrEmpty() }
    )

    private fun look(link: EnrolmentLink) {
        joining.follow()
        asking?.cancel()
        stage.value = known()
        if (joining.found == null) {
            ask {
                val problem = problemOf { session.device.findSite(link).let { joining.found = it } }
                stage.value =
                    if (problem == null) known() else JoinStage.Unanswered(link.url, problem.code.key)
            }
        }
    }

    /** Waits for an answer, and says so when that takes longer than a person expects. */
    private fun ask(question: suspend () -> Unit) {
        asking?.cancel()
        asking = scope.launch {
            val patience = launch {
                delay(SLOW_AFTER_MS)
                stage.update { it.slowly() }
            }
            question()
            patience.cancel()
        }
    }

    private fun JoinStage.slowly(): JoinStage = when (this) {
        is JoinStage.Asking -> copy(slow = true)
        is JoinStage.Found -> copy(slow = this.joining)
        else -> this
    }

    override fun askAgain() {
        joining.link.value?.let(::look)
    }

    override fun join() {
        val site = joining.found ?: return
        if ((stage.value as? JoinStage.Found)?.joining != false) return
        joining.confirmed = true
        if (joining.question == null) send(site) else showKnown()
    }

    override fun trust() {
        val site = joining.found ?: return
        if (stage.value !is JoinStage.NewKey || !isRead()) return
        joining.trusted = site.newKey
        send(site)
    }

    private fun isRead() = shown.elapsedNow() >= READ_WITHIN

    private fun showKnown() {
        stage.value = known()
        shown = time.markNow()
    }

    private fun send(site: FoundSite) {
        val asked = found(site).copy(joining = true)
        stage.value = asked
        ask {
            var problem = problemOf {
                joining.enrolment = session.device.enrol(site.link, joining.trusted)
                session.read()
            }
            // Only now the server may have said that it is a site which this phone knows.
            val looksAgain = problem?.code == Code.NEW_KEY
            if (looksAgain) problem = problemOf { joining.found = session.device.findSite(site.link) }
            when {
                problem != null -> stage.value = asked.copy(joining = false, problem = problem.code.key)
                looksAgain -> showKnown()
                else -> host.go(EnrolDestination.ChoosePin)
            }
        }
    }

    /** The store keeps the two keys of this attempt, and with them the same code works again. */
    override fun stopWaiting() {
        asking?.cancel()
        stage.update { if (it is JoinStage.Found) it.copy(joining = false, slow = false) else it }
    }

    override fun different() {
        asking?.cancel()
        stage.value = JoinStage.Different
    }

    override fun stop() {
        val now = stage.value
        if (now is JoinStage.NewKey && !isRead()) return
        asking?.cancel()
        val codeIsSpent = (now as? JoinStage.Found)?.problem == Code.CODE_INVALID.key
        when {
            // Perhaps there is only a slip in what was typed, so it is still there.
            joining.typed && now is JoinStage.Unanswered -> host.go(EnrolDestination.TypeCode)

            joining.typed && codeIsSpent -> {
                if (holdsCode(joining.address.text)) joining.address.clearText()
                joining.code.clearText()
                host.go(EnrolDestination.TypeCode)
            }

            else -> {
                joining.forget()
                host.go(EnrolDestination.Join)
            }
        }
    }
}
