// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import androidx.compose.material3.SnackbarHostState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.StateFlow

/** What one screen shows and what its buttons do. Made by [hold], shown by [WorkScreen]. */
sealed interface WorkHolder

/** The holder of one of the four main screens, which have the same [frame] around them. */
internal sealed interface MainHolder : WorkHolder {
    val frame: FrameHolder
}

/**
 * What the screen for this [place] needs, or null for a place that this module does not show. [scope] ends when the
 * person leaves the place or the store is locked, and works on the main thread.
 */
fun Desk.hold(place: WorkPlace, scope: CoroutineScope): WorkHolder? = when (place) {
    WorkPlace.Main.FORMS -> FormsHolder(this, scope)

    WorkPlace.Main.DRAFTS -> DraftsHolder(this, scope)

    // Whoever comes here anew sees everything again.
    WorkPlace.Main.OUTBOX -> outbox.also { it.search("") }

    WorkPlace.Main.MORE -> MoreHolder(this, scope)

    is WorkPlace.Record -> RecordHolder(this, scope, place.record)

    is WorkPlace.Keys -> KeysHolder(this, scope, place.form)

    WorkPlace.Messages -> MessagesHolder(this, scope)

    is WorkPlace.Message -> MessageHolder(this, scope, place.message)

    WorkPlace.Lists -> ListsHolder(this, scope)

    is WorkPlace.SharedList -> ListHolder(this, scope, place.list)

    is WorkPlace.Entry -> EntryHolder(this, scope, place.list, place.row)

    WorkPlace.Settings -> SettingsHolder(this, scope)

    WorkPlace.ChangePin -> ChangePinHolder(this, scope)

    WorkPlace.About -> AboutHolder(this, scope)

    WorkPlace.Licences -> LicencesHolder(this, scope)

    WorkPlace.Leave -> LeaveHolder(this, scope)

    is WorkPlace.NewRecord, is WorkPlace.Draft, is WorkPlace.Correction, is WorkPlace.Answers -> null

    WorkPlace.Join, WorkPlace.Earlier -> null

    WorkPlace.PhoneClock, WorkPlace.PhoneStorage, WorkPlace.NewVersion -> null
}

/** Where the screens of this module show what [WorkHost.say] was given. */
internal val LocalSnackbars = staticCompositionLocalOf<SnackbarHostState?> { null }

/** The screen that belongs to a [holder]. The app shows short messages in [snackbars], whichever screen is open. */
@Composable
fun WorkScreen(holder: WorkHolder, snackbars: SnackbarHostState) =
    CompositionLocalProvider(LocalSnackbars provides snackbars) {
        when (holder) {
            is MainHolder -> OneOfFour(holder)
            is RecordHolder -> RecordScreen(holder.state.now(), holder.actions)
            is KeysHolder -> KeysScreen(holder.state.now(), holder.actions)
            is MessagesHolder -> MessagesScreen(holder.state.now(), holder.actions)
            is MessageHolder -> MessageScreen(holder.state.now(), holder.actions)
            is ListsHolder -> ListsScreen(holder.state.now(), holder.actions)
            is ListHolder -> ListScreen(holder.state.now(), holder.actions)
            is EntryHolder -> EntryScreen(holder.state.now(), holder.actions)
            is SettingsHolder -> SettingsScreen(holder.state.now(), holder.actions)
            is ChangePinHolder -> ChangePinScreen(holder.state.now(), holder.actions)
            is AboutHolder -> AboutScreen(holder.state.now(), holder.actions)
            is LicencesHolder -> LicencesScreen(holder.state.now(), holder.actions)
            is LeaveHolder -> LeaveScreen(holder.state.now(), holder.actions)
        }
    }

@Composable
private fun OneOfFour(holder: MainHolder) {
    val frame = holder.frame.state.now()
    val actions = holder.frame.actions
    when (holder) {
        is FormsHolder -> FormsScreen(holder.state.now(), frame, actions, holder::retry)
        is DraftsHolder -> DraftsScreen(holder.state.now(), frame, actions, holder.actions)
        is OutboxHolder -> OutboxScreen(holder.state.now(), frame, actions, holder::search, holder::retry)
        is MoreHolder -> MoreScreen(holder.state.now(), frame, actions)
    }
}

/** Read only while the app is on the screen. */
@Composable
private fun <T> StateFlow<T>.now(): T = collectAsStateWithLifecycle().value
