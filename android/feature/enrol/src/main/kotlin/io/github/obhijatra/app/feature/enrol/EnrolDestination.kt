// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import androidx.annotation.StringRes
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

    /** In front of everything else for as long as nobody has entered a PIN. */
    data object Unlock : EnrolDestination

    /** What these two show belongs to somebody who has entered their PIN; everything else can be seen without one. */
    val needsPin: Boolean get() = this == Earlier || this == FirstForms
}

/**
 * What this module needs from the app around it. Everything here may be called twice without harm, and is called on
 * the main thread.
 */
interface EnrolHost {
    /**
     * Shows this screen in place of the one of this module that is shown now. Each of them knows itself where "back"
     * leads, so the app need not remember those that were passed. Somebody's work that was open stays behind it.
     */
    fun go(to: EnrolDestination)

    /**
     * Takes away the screen of this module that is shown now. What was behind it comes back, or if there is nothing,
     * what [whereTo] says.
     */
    fun leave()

    /**
     * Somebody has just joined and is working from now on. Behind [first] stand their forms, and nothing that
     * anybody else had open.
     */
    fun joined(first: EnrolDestination)

    /** Changes the language of the app, for which Android may draw the activity again. */
    fun choose(language: Language)

    /** Says for a moment, on whatever screen comes next, that something is done. */
    fun say(@StringRes words: Int)
}
