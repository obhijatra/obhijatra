// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import android.content.Context
import androidx.compose.runtime.Immutable
import io.github.obhijatra.app.core.designsystem.Appearance
import io.github.obhijatra.app.core.strings.Language
import io.github.obhijatra.app.sync.device.phone.NetworkFacts
import java.io.Reader
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.StateFlow

/** How the app speaks and looks. The phone keeps it outside every store, because the lock screen needs it too. */
@Immutable
data class Looks(val language: Language, val banglaDigits: Boolean = true, val appearance: Appearance = Appearance())

/** @property used how many bytes the app keeps on this phone, and [free] how much room is left for it. */
data class Room(val used: Long, val free: Long)

/**
 * The server that a person has joined.
 *
 * @property fingerprint of its key, as long as it is.
 * @property device the ID by which it knows this phone.
 */
data class ServerFacts(val address: String, val fingerprint: String, val device: String)

/** What the screens of this module need from the app around them. Called on the main thread unless it says otherwise. */
interface WorkHost {
    /**
     * Ends only with the app, and works on the main thread: for what has to come to its end although the person has
     * left the screen.
     */
    val lasting: CoroutineScope

    /** For putting long lists together and for reading files. */
    val work: CoroutineDispatcher

    /** What the system says about the connection. Large files may have to wait for one that is not metered. */
    val network: StateFlow<NetworkFacts>

    /** The version of the app, as people see it. */
    val version: String

    val looks: StateFlow<Looks>

    /** Keeps these looks and shows the app in them. */
    fun change(looks: Looks)

    /**
     * Goes to a place, also to one that another module shows or that is a page of Android's settings. With [instead]
     * it takes the place of the screen that is open, so that the way back does not lead there again.
     */
    fun go(place: WorkPlace, instead: Boolean = false)

    /** Leaves the screen that is open. */
    fun back()

    /** Shows a short message at the foot of whatever screen is open then. [text] gets the language on screen. */
    fun say(text: Context.() -> String)

    /** Called on [work]. */
    fun room(): Room

    /** Of the person who is working. May be called on any thread. */
    suspend fun server(): ServerFacts

    /**
     * What has to be shown about the software of others: their licences and which libraries there are. Called on
     * [work] whenever the texts are to be read; each is closed after that.
     */
    fun licences(): List<Reader>
}
