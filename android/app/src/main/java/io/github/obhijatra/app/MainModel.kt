// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import android.app.Activity
import android.content.Context
import android.os.Bundle
import androidx.compose.material3.SnackbarHostState
import androidx.lifecycle.SavedStateHandle
import androidx.lifecycle.ViewModel
import androidx.lifecycle.ViewModelProvider.AndroidViewModelFactory.Companion.APPLICATION_KEY
import androidx.lifecycle.createSavedStateHandle
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import io.github.obhijatra.app.core.strings.LanguageChoice
import io.github.obhijatra.app.core.strings.inAppLanguage
import io.github.obhijatra.app.feature.enrol.EnrolDestination
import io.github.obhijatra.app.places.Place
import io.github.obhijatra.app.places.Places
import io.github.obhijatra.app.sync.device.Now
import kotlinx.coroutines.channels.Channel
import kotlinx.coroutines.channels.ReceiveChannel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.merge
import kotlinx.coroutines.launch

/** What [MainActivity] shows, kept while the phone is turned. */
class MainModel(private val app: ObhijatraApp, saved: SavedStateHandle) : ViewModel() {
    val places = Places(viewModelScope.coroutineContext, saved.get<Bundle>(PLACES)?.getString(PLACES))
    private val state = MutableStateFlow<Opening>(Opening.Soon)

    /** The same as in [ObhijatraApp.opening], but [places] are ready when it is done. */
    val opening: StateFlow<Opening> = state.asStateFlow()
    private val covering = MutableStateFlow(false)

    /** True while the screens may not be seen, although nobody has locked them yet. */
    val covered: StateFlow<Boolean> = covering.asStateFlow()
    private val offered = MutableStateFlow<String?>(null)

    /** A text with a link to a server in it, or without one, that another app has handed over. */
    val offer: StateFlow<String?> = offered.asStateFlow()
    private val asked = Channel<Activity.() -> Unit>(Channel.UNLIMITED)

    /** What needs the window itself. It takes each once, as soon as it is on the screen. */
    internal val forWindow: ReceiveChannel<Activity.() -> Unit> = asked

    /** Short messages. They stay when another place is shown meanwhile, also when that is the lock. */
    val messages = SnackbarHostState()

    init {
        // Asked only when Android stops the activity, and then only for IDs.
        saved.setSavedStateProvider(PLACES) { Bundle().apply { putString(PLACES, places.toText()) } }
        viewModelScope.launch {
            app.opening.collectLatest { now ->
                if (now is Opening.Done) follow(now) else state.value = now
            }
        }
    }

    private suspend fun follow(done: Opening.Done) {
        val session = done.graph.session
        val covers = done.graph.autoLock.covers
        merge(session.now, covers).collect {
            // In this order: it stops covering only after somebody was locked out.
            val stillCovers = covers.value
            goWhereNeeded(session.now.value)
            covering.value = stillCovers
            state.value = done
        }
    }

    /** Who is working has changed, or who uses this phone. */
    private fun goWhereNeeded(now: Now) {
        places.works(now.working?.vault?.person)
        val at = places.now.value.entry?.place
        val isOnlyForPeople = at != null && !at.isOpen
        when {
            at == null -> places.begin(firstPlace(now))
            now.people.isEmpty() && isOnlyForPeople -> places.begin(firstPlace(now))
            now.people.isNotEmpty() && at == NOBODY_YET -> places.begin(Place.Forms)
        }
    }

    private fun firstPlace(now: Now): Place = when {
        // Their code has been used. Without a PIN the place on the server would be lost.
        now.unfinished != null -> Place.Joining(EnrolDestination.ChoosePin)

        now.people.isNotEmpty() -> Place.Forms

        now.emptied || LanguageChoice.chosen(app) != null -> Place.Joining(EnrolDestination.Join)

        else -> NOBODY_YET
    }

    /** Takes up a text from another app until [offerTaken]. */
    fun offer(text: String) {
        offered.value = text
    }

    fun offerTaken() {
        offered.value = null
    }

    /** For holders, which outlive the window: it is made anew when the phone is turned or the language changes. */
    fun inWindow(what: Activity.() -> Unit) {
        asked.trySend(what)
    }

    /** Shows a short message, in place of the one before. [words] gets the language of the app. */
    fun say(words: Context.() -> String) {
        val text = app.inAppLanguage().words()
        messages.currentSnackbarData?.dismiss()
        viewModelScope.launch { messages.showSnackbar(text) }
    }

    companion object {
        private const val PLACES = "places"
        private val NOBODY_YET: Place = Place.Joining(EnrolDestination.ChooseLanguage)

        val Factory = viewModelFactory {
            initializer { MainModel(this[APPLICATION_KEY] as ObhijatraApp, createSavedStateHandle()) }
        }
    }
}
