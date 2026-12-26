// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.fill

import android.content.Context
import io.github.obhijatra.app.feature.work.WorkPlace

/** What somebody wants to fill in. */
sealed interface Task {
    /** A new record of this form. */
    data class New(val form: String) : Task

    /** A draft goes on. */
    data class Draft(val record: String) : Task

    /** A finished record is corrected. A correction that was begun before goes on. */
    data class Correct(val record: String) : Task

    companion object {
        /** Null for places where nothing is filled in. */
        fun at(place: WorkPlace): Task? = when (place) {
            is WorkPlace.NewRecord -> New(place.form)
            is WorkPlace.Draft -> Draft(place.record)
            is WorkPlace.Correction -> Correct(place.record)
            else -> null
        }
    }
}

/** What the screens for filling in and for reading answers need of the app around them. Called on the main thread. */
interface FormsHost {
    /**
     * The ID under which the server knows this phone, for forms that ask for it. Null leaves that field of the form
     * empty.
     */
    suspend fun device(): String?

    /** The language that the app is shown in now; asked for each time it is needed. */
    fun words(): Context

    /** The person is done here. Everything that should be kept has been. */
    fun back()

    /** To the list of forms, whatever lies in between. */
    fun toForms()

    /** To the keys of a form that the person has not accepted yet; from there it leads on to a new record. */
    fun compareKeys(form: String)

    /** To where a newer version of the app can be found. */
    fun newVersion()

    /** Answers are on the screen from now on, or not any more: keep them out of screenshots and the recent apps. */
    fun answersOnScreen(shown: Boolean)

    /** Calls [forget] when the phone is short of memory, until the result is closed. */
    fun whenShortOfMemory(forget: () -> Unit): AutoCloseable
}
