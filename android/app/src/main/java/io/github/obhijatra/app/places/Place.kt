// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.places

import io.github.obhijatra.app.feature.enrol.EnrolDestination
import io.github.obhijatra.app.feature.work.WorkPlace
import java.net.URLDecoder
import java.net.URLEncoder

/** Everywhere that a person can be in the app. */
sealed interface Place {
    /** True where nobody needs to have entered a PIN. Everything else is hidden while the app is locked. */
    val isOpen: Boolean

    data class Joining(val at: EnrolDestination) : Place {
        override val isOpen: Boolean
            get() = when (at) {
                EnrolDestination.ChooseLanguage,
                EnrolDestination.Join,
                EnrolDestination.Scan,
                EnrolDestination.TypeCode,
                EnrolDestination.CheckServer,
                EnrolDestination.ChoosePin -> true

                EnrolDestination.Earlier,
                EnrolDestination.FirstForms,
                EnrolDestination.Unlock -> false
            }
    }

    data class Working(val at: WorkPlace) : Place {
        override val isOpen: Boolean get() = false
    }

    companion object {
        val Forms: Place = Working(WorkPlace.Main.FORMS)

        /** What stands in place of everything that is not open while nobody is working. Nobody goes there. */
        val Lock: Place = Joining(EnrolDestination.Unlock)
    }
}

/** The one of the four places at the foot of the screen that this is, or null. */
internal val Place.tab: WorkPlace.Main? get() = (this as? Place.Working)?.at as? WorkPlace.Main

/**
 * Where in the app this leads, or null when it leads out of it, to a page of Android or of the web: see
 * [io.github.obhijatra.app.openOutside].
 */
fun WorkPlace.inTheApp(): Place? = when (this) {
    WorkPlace.Join -> Place.Joining(EnrolDestination.Join)
    WorkPlace.Earlier -> Place.Joining(EnrolDestination.Earlier)
    WorkPlace.PhoneClock, WorkPlace.PhoneStorage, WorkPlace.NewVersion -> null
    else -> Place.Working(this)
}

/**
 * The place in one line, as Android keeps it for the time after it has ended the app; null for places that nobody
 * comes back to after that. It names records and forms only by their IDs.
 */
internal fun Place.toLine(): String? = when (this) {
    is Place.Joining -> lineOf(at)
    is Place.Working -> lineOf(at)
}?.joinToString("/") { URLEncoder.encode(it, UTF_8) }

private fun lineOf(at: EnrolDestination): List<String>? = when (at) {
    EnrolDestination.Earlier -> listOf("earlier")
    EnrolDestination.FirstForms -> listOf("first")
    else -> null
}

private fun lineOf(at: WorkPlace): List<String>? = when (at) {
    is WorkPlace.Main -> listOf("main", at.name)
    is WorkPlace.Record -> listOf("record", at.record)
    is WorkPlace.Keys -> listOf("keys", at.form)
    WorkPlace.Messages -> listOf("messages")
    is WorkPlace.Message -> listOf("message", at.message)
    WorkPlace.Lists -> listOf("lists")
    is WorkPlace.SharedList -> listOf("list", at.list)
    is WorkPlace.Entry -> listOf("entry", at.list, at.row)
    WorkPlace.Settings -> listOf("settings")
    WorkPlace.ChangePin -> listOf("pin")
    WorkPlace.About -> listOf("about")
    WorkPlace.Licences -> listOf("licences")
    WorkPlace.Leave -> listOf("leave")
    is WorkPlace.NewRecord -> listOf("new", at.form)
    is WorkPlace.Draft -> listOf("draft", at.record)
    is WorkPlace.Correction -> listOf("correction", at.record)
    is WorkPlace.Answers -> listOf("answers", at.record)
    WorkPlace.Join, WorkPlace.Earlier -> null
    WorkPlace.PhoneClock, WorkPlace.PhoneStorage, WorkPlace.NewVersion -> null
}

/** Reads what [toLine] wrote. Null for anything else, for example from another version of the app. */
internal fun placeOf(line: String): Place? {
    val parts = try {
        line.split('/').map { URLDecoder.decode(it, UTF_8) }
    } catch (_: IllegalArgumentException) {
        return null
    }
    val simple = parts.singleOrNull()
    if (simple == "earlier") return Place.Joining(EnrolDestination.Earlier)
    if (simple == "first") return Place.Joining(EnrolDestination.FirstForms)
    return (if (simple == null) withIds(parts.first(), parts.drop(1)) else simplePlaces[simple])?.let(Place::Working)
}

private fun withIds(kind: String, ids: List<String>): WorkPlace? = when {
    kind == "entry" -> if (ids.size == 2) WorkPlace.Entry(ids[0], ids[1]) else null
    ids.size != 1 -> null
    kind == "main" -> WorkPlace.Main.entries.find { it.name == ids[0] }
    else -> placesWithId[kind]?.invoke(ids[0])
}

private val simplePlaces = mapOf(
    "messages" to WorkPlace.Messages,
    "lists" to WorkPlace.Lists,
    "settings" to WorkPlace.Settings,
    "pin" to WorkPlace.ChangePin,
    "about" to WorkPlace.About,
    "licences" to WorkPlace.Licences,
    "leave" to WorkPlace.Leave
)

private val placesWithId = mapOf<String, (String) -> WorkPlace>(
    "record" to WorkPlace::Record,
    "keys" to WorkPlace::Keys,
    "message" to WorkPlace::Message,
    "list" to WorkPlace::SharedList,
    "new" to WorkPlace::NewRecord,
    "draft" to WorkPlace::Draft,
    "correction" to WorkPlace::Correction,
    "answers" to WorkPlace::Answers
)

// By its name: the functions that take a Charset came with Android 13.
private const val UTF_8 = "UTF-8"
