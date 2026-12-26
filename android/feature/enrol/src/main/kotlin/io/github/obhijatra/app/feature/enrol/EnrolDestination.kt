// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import io.github.obhijatra.app.core.strings.Language

/** The screens of this module, in the order in which a new person meets them. The app keeps which one is shown. */
sealed interface EnrolDestination {
    /** Only when the app is opened for the very first time. */
    data object ChooseLanguage : EnrolDestination

    data object Join : EnrolDestination

    data object Scan : EnrolDestination

    data object TypeCode : EnrolDestination

    /** Which server this is, and joining it. */
    data object CheckServer : EnrolDestination

    /** Also where the app begins again when it was closed between joining and choosing a PIN. */
    data object ChoosePin : EnrolDestination

    /** What the person left on this phone before joining again; reached from the page "More" as well. */
    data object Earlier : EnrolDestination

    data object FirstForms : EnrolDestination

    /** In place of everything else for as long as nobody has entered a PIN. */
    data object Unlock : EnrolDestination
}

/** What this module needs from the app around it. */
interface EnrolHost {
    fun go(to: EnrolDestination)

    /** Back to where the person came from: the lock, or the page "More". */
    fun leave()

    /** Somebody has unlocked the app or is done with joining: on to the forms. */
    fun work()

    /** Changes the language of the app, for which Android draws the activity again. */
    fun choose(language: Language)
}
