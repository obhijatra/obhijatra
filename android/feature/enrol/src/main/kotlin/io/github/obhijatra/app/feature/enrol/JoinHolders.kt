// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import io.github.obhijatra.app.capture.CapturedFile
import io.github.obhijatra.app.capture.code.CodeKind
import io.github.obhijatra.app.capture.code.codeInPicture
import io.github.obhijatra.app.capture.files.Choice
import io.github.obhijatra.app.core.strings.Language
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.Now
import io.github.obhijatra.app.sync.device.Session
import io.github.obhijatra.app.sync.device.sync.readTyped
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

// The way to a link: a language, the choice between scanning and typing, and both of these.

/** Fills [LanguageScreen]. */
class LanguageHolder(private val joining: Joining, private val host: EnrolHost) {
    fun choose(language: Language) {
        host.choose(language)
        // Whoever opened a link has waited for this.
        host.go(if (joining.offered) EnrolDestination.CheckServer else EnrolDestination.Join)
    }
}

/** Fills [JoinScreen]. */
class JoinHolder(
    private val session: Session,
    private val joining: Joining,
    scope: CoroutineScope,
    private val host: EnrolHost
) : JoinActions {
    val state: StateFlow<JoinState> =
        session.now.map(::shown).stateIn(scope, SharingStarted.Eagerly, shown(session.now.value))

    private fun shown(now: Now) = JoinState(stepOf(1, now), others = now.people.isNotEmpty(), emptied = now.emptied)

    override fun back() {
        joining.forget()
        // On a phone that nobody uses there is nothing else behind this.
        if (session.now.value.people.isEmpty()) host.go(EnrolDestination.ChooseLanguage) else host.leave()
    }

    override fun scan() = host.go(EnrolDestination.Scan)

    override fun type() = host.go(EnrolDestination.TypeCode)
}

/**
 * Fills [ScanScreen].
 *
 * @param codeIn finds the code in a photo; throws when the photo cannot be read.
 */
class ScanHolder(
    session: Session,
    private val joining: Joining,
    private val scope: CoroutineScope,
    private val host: EnrolHost,
    private val codeIn: suspend (CapturedFile) -> String? = { codeInPicture(it, setOf(CodeKind.Qr))?.text }
) : ScanActions {
    private val shown = MutableStateFlow(ScanState(stepOf(1, session.now.value)))
    val state: StateFlow<ScanState> = shown.asStateFlow()

    override fun back() = host.go(EnrolDestination.Join)

    override fun type() = host.go(EnrolDestination.TypeCode)

    override fun again() = shown.update { it.copy(problem = null) }

    override fun read(text: String) {
        // The camera may have seen another code at the moment in which it was switched off.
        if (shown.value.problem == null) take(text)
    }

    private fun take(text: String) {
        val link = linkIn(text) ?: return shown.update { it.copy(problem = ScanProblem.OTHER_CODE) }
        joining.take(link, typed = false)
        host.go(EnrolDestination.CheckServer)
    }

    override fun photo(choice: Choice) {
        if (shown.value.busy) return
        val file = (choice as? Choice.Chosen)?.file
            ?: return shown.update { it.copy(problem = ScanProblem.PHOTO_UNREADABLE) }
        shown.update { it.copy(problem = null, busy = true) }
        scope.launch {
            var text: String? = null
            val failed = problemOf { text = codeIn(file) } != null
            val problem = when {
                failed -> ScanProblem.PHOTO_UNREADABLE
                text == null -> ScanProblem.NOTHING_IN_PHOTO
                else -> null
            }
            shown.update { it.copy(problem = problem, busy = false) }
            text?.let(::take)
        }
    }
}

/** Fills [JoinTypeScreen]. What is typed stays until the attempt is over, also while the server is being asked. */
class JoinTypeHolder(session: Session, private val joining: Joining, private val host: EnrolHost) : JoinTypeActions {
    private val shown = MutableStateFlow(JoinTypeState(stepOf(1, session.now.value), joining.address, joining.code))
    val state: StateFlow<JoinTypeState> = shown.asStateFlow()

    override fun back() = host.go(EnrolDestination.Join)

    override fun goOn() {
        val address = joining.address.text
        val problem = try {
            val link = if (holdsCode(address)) {
                linkIn(address) ?: throw DeviceError(DeviceError.Code.BAD_LINK)
            } else {
                readTyped(address.toString(), joining.code.text.toString())
            }
            joining.take(link, typed = true)
            null
        } catch (e: DeviceError) {
            e.code.key
        }
        shown.update { it.copy(problem = problem) }
        if (problem == null) host.go(EnrolDestination.CheckServer)
    }
}
