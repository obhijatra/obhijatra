// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import io.github.obhijatra.app.sync.device.Now

/** What the app shows when it asks [whereTo]. */
data class Here(
    /** The screen of this module that is in front; null when there is somebody's work, or nothing yet. */
    val screen: EnrolDestination? = null,
    /** The ID of the person whose work is open, be it on the screen or behind it; null for nobody. */
    val person: String? = null,
    /** The app has just started. What was open last time may be behind already, but nothing is on the screen. */
    val opening: Boolean = false
)

/** Where somebody comes without having pressed anything. */
sealed interface Way {
    /** What is on the screen stays, or nothing is known yet. */
    data object Stay : Way

    /** This screen comes to the front. Whatever is open behind it stays there, and cannot be reached. */
    data class Show(val screen: EnrolDestination) : Way

    /** The person who is working goes on where they were. */
    data object GoOn : Way

    /** The person who is working begins with their forms. What is open belongs to somebody else and has to go. */
    data object Begin : Way
}

/**
 * Where to be now. The app asks when it opens, whenever [Now] has changed, when a link was opened from outside, and
 * after a screen here has gone. Asking once more does no harm.
 *
 * Screens of joining are not opened again after the app was closed: what they were about is gone by then.
 *
 * @param languageChosen somebody has chosen the language of the app.
 * @param offered see [Joining.offered].
 */
fun whereTo(now: Now, here: Here, languageChosen: Boolean, offered: Boolean): Way {
    val nobody = now.people.isEmpty()
    // Whoever worked here until the office emptied the phone was content with its language.
    val asksLanguage = nobody && !languageChosen && !now.emptied
    return when {
        !now.started -> Way.Stay

        // Their code has been used. Without a PIN the place on the server would be lost.
        here.opening && now.unfinished != null -> Way.Show(EnrolDestination.ChoosePin)

        here.screen in goOnBySelf -> Way.Stay

        here.opening && asksLanguage -> Way.Show(EnrolDestination.ChooseLanguage)

        offered -> Way.Show(EnrolDestination.CheckServer)

        here.screen in ofJoining -> Way.Stay

        asksLanguage -> Way.Show(EnrolDestination.ChooseLanguage)

        nobody -> Way.Show(EnrolDestination.Join)

        now.working == null ->
            if (here.screen == EnrolDestination.Unlock) Way.Stay else Way.Show(EnrolDestination.Unlock)

        now.person?.id != here.person -> Way.Begin

        here.opening || here.screen == EnrolDestination.Unlock -> Way.GoOn

        else -> Way.Stay
    }
}

/**
 * A link that comes while one of these is shown changes nothing about where to be: the first goes on to it by itself,
 * the second shows whichever server the link names, and from the third nobody may be taken away.
 */
private val goOnBySelf =
    setOf(EnrolDestination.ChooseLanguage, EnrolDestination.CheckServer, EnrolDestination.ChoosePin)

private val ofJoining = setOf(EnrolDestination.Join, EnrolDestination.Scan, EnrolDestination.TypeCode)
