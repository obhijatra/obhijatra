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
import io.github.obhijatra.app.core.strings.inAppLanguage
import io.github.obhijatra.app.places.Places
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

    /** Came before the app had started. */
    private var offered: String? = null
    private val asked = Channel<Activity.() -> Unit>(Channel.UNLIMITED)

    /** What needs the window itself. It takes each once, as soon as it is on the screen. */
    internal val forWindow: ReceiveChannel<Activity.() -> Unit> = asked

    /** What the screens get from the app. There when [opening] is done. */
    internal lateinit var hosts: Hosts
        private set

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
        hosts = Hosts(app, done.graph, this)
        offered?.let(hosts::offer)
        offered = null
        merge(session.now, covers).collect {
            // In this order: it stops covering only after somebody was locked out.
            val stillCovers = covers.value
            hosts.lead()
            covering.value = stillCovers
            state.value = done
        }
    }

    /** Takes up a text that another app has handed over, with a link to a server in it or without one. */
    fun offer(text: String) {
        if (::hosts.isInitialized) hosts.offer(text) else offered = text
    }

    /** The window has been made, for the first time or again. */
    fun windowIsNew() {
        if (::hosts.isInitialized) hosts.windowIsNew()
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

        val Factory = viewModelFactory {
            initializer { MainModel(this[APPLICATION_KEY] as ObhijatraApp, createSavedStateHandle()) }
        }
    }
}
