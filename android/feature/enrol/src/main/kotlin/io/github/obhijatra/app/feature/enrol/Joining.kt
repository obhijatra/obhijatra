// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import androidx.compose.foundation.text.input.TextFieldState
import androidx.compose.foundation.text.input.clearText
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.Enrolment
import io.github.obhijatra.app.sync.device.FoundSite
import io.github.obhijatra.app.sync.device.NewKey
import io.github.obhijatra.app.sync.device.Now
import io.github.obhijatra.app.sync.device.sync.EnrolmentLink
import io.github.obhijatra.app.sync.device.sync.readLink
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/**
 * What the screens of joining have in common: the link that was read, the server that was found, the place on it that
 * still lacks a PIN, and what was typed. There is one for the whole app, and each attempt begins it anew.
 *
 * Nothing of it is ever written to the disk. The code in a link works once, and whoever closes the app before it was
 * sent still has the link. Only for the main thread.
 */
class Joining {
    private val read = MutableStateFlow<EnrolmentLink?>(null)

    /** The link that was scanned, typed or opened, until the person has decided about it. */
    val link: StateFlow<EnrolmentLink?> = read.asStateFlow()

    /** Something was opened from outside, and the app has not followed it yet. */
    var offered: Boolean = false
        private set

    internal val address = TextFieldState()
    internal val code = TextFieldState()

    /** The person typed or pasted the link, so that is where they may correct it. */
    internal var typed: Boolean = false
        private set

    /** The server of [link], once it has said who it is. */
    internal var found: FoundSite? = null

    /** The person has said that [found] is the right server. */
    internal var confirmed: Boolean = false

    /** The new key of [found] that the person trusts, after having been asked about it. */
    internal var trusted: NewKey? = null

    /** What the person still has to be asked about [found] before the code may go; see [NewKey]. */
    internal val question: NewKey? get() = found?.newKey.takeIf { confirmed && it != trusted }

    internal var enrolment: Enrolment? = null

    /** How many steps it was for the person who has just joined; see [stepOf]. */
    internal var steps: Int? = null

    /**
     * Takes up a text that another app has handed over: a link, or a message with one in it. Afterwards ask [whereTo].
     * Without a link in it that leads to the choice between scanning and typing.
     */
    fun offer(text: String) {
        val link = linkIn(text)
        if (link == null) forgetServer() else take(link, typed = false)
        offered = true
    }

    /** The app shows what was offered. */
    internal fun follow() {
        offered = false
    }

    internal fun take(link: EnrolmentLink, typed: Boolean) {
        // The same one once more changes nothing about what is known already.
        if (link != read.value) forgetFound()
        read.value = link
        this.typed = typed
        offered = false
    }

    private fun forgetServer() {
        read.value = null
        forgetFound()
        typed = false
    }

    internal fun forgetFound() {
        found = null
        confirmed = false
        trusted = null
    }

    /** Forgets everything that was begun. */
    internal fun forget() {
        forgetServer()
        offered = false
        enrolment = null
        address.clearText()
        code.clearText()
    }
}

/**
 * The link of a code, wherever it stands in a text: people copy whole messages. Chat apps like to show a link without
 * its beginning, and then it is copied like that. Null if there is none.
 */
internal fun linkIn(text: CharSequence): EnrolmentLink? {
    val found = LINK.find(text)?.value ?: return null
    return try {
        readLink(if ("://" in found) found else "https://$found")
    } catch (_: DeviceError) {
        null
    }
}

private val LINK = Regex(
    "(https?://[^\\s#]+|[^\\s/#:]+(:[0-9]+)?(/[^\\s#]*)?)#e=[^\\s.]+\\.[a-z0-9_-]{43}(?![a-z0-9_-])",
    RegexOption.IGNORE_CASE
)

/**
 * Where somebody is who does the [n]th thing after choosing a language: joining, choosing a PIN, fetching the forms.
 * Only the first person on a phone was asked for the language before.
 */
internal fun stepOf(n: Int, now: Now): Step =
    if (now.people.isEmpty() && !now.emptied) Step(n + 1, WITH_LANGUAGE) else Step(n, WITHOUT_LANGUAGE)

internal const val WITH_LANGUAGE = 4
internal const val WITHOUT_LANGUAGE = 3
