// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

/** Every place that the screens of this module lead to. `:app` decides how to get there and back. */
sealed interface WorkPlace {
    /** The four places at the foot of the first screen. */
    enum class Main : WorkPlace { FORMS, DRAFTS, OUTBOX, MORE }

    data class Record(val record: String) : WorkPlace

    /** Who can read the records of a form, and whether the person accepts them. */
    data class Keys(val form: String) : WorkPlace

    data object Messages : WorkPlace

    data class Message(val message: String) : WorkPlace

    data object Lists : WorkPlace

    data class SharedList(val list: String) : WorkPlace

    data class Entry(val list: String, val row: String) : WorkPlace

    data object Settings : WorkPlace

    data object ChangePin : WorkPlace

    data object About : WorkPlace

    data object Licences : WorkPlace

    data object Leave : WorkPlace

    /** Filling in a form from its beginning. */
    data class NewRecord(val form: String) : WorkPlace

    /** Going on with a draft. A correction that was begun is a draft as well. */
    data class Draft(val record: String) : WorkPlace

    /** Beginning to correct a finished record. */
    data class Correction(val record: String) : WorkPlace

    /** Reading the answers of a finished record. */
    data class Answers(val record: String) : WorkPlace

    /** Joining a server: for somebody else on this phone, with a new code, or at a new address. */
    data object Join : WorkPlace

    /** What the person left on this phone before joining again. */
    data object Earlier : WorkPlace

    /** Android's settings for date and time. */
    data object PhoneClock : WorkPlace

    /** Android's settings for storage. */
    data object PhoneStorage : WorkPlace

    /** Where a newer version of the app can be found. */
    data object NewVersion : WorkPlace
}
