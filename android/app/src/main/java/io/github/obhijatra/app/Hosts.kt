// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import android.content.Context
import io.github.obhijatra.app.core.strings.Language
import io.github.obhijatra.app.core.strings.LanguageChoice
import io.github.obhijatra.app.core.strings.inAppLanguage
import io.github.obhijatra.app.feature.enrol.Enrol
import io.github.obhijatra.app.feature.enrol.EnrolDestination
import io.github.obhijatra.app.feature.enrol.EnrolHost
import io.github.obhijatra.app.feature.enrol.Here
import io.github.obhijatra.app.feature.enrol.Joining
import io.github.obhijatra.app.feature.enrol.Way
import io.github.obhijatra.app.feature.enrol.whereTo
import io.github.obhijatra.app.feature.work.Looks
import io.github.obhijatra.app.feature.work.Room
import io.github.obhijatra.app.feature.work.WorkHost
import io.github.obhijatra.app.feature.work.WorkPlace
import io.github.obhijatra.app.fill.FormsHost
import io.github.obhijatra.app.places.Place
import io.github.obhijatra.app.places.Places
import io.github.obhijatra.app.places.inTheApp
import io.github.obhijatra.app.sync.device.DeviceError
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow

/**
 * What the screens of all parts need from the app around them, and who leads where. It lives as long as [MainModel],
 * so whatever needs a window goes through [MainModel.inWindow].
 */
internal class Hosts(private val app: ObhijatraApp, private val graph: AppGraph, private val model: MainModel) :
    EnrolHost,
    WorkHost,
    FormsHost {
    private val places: Places get() = model.places
    private val joining = Joining()
    override val network = graph.phone.network.facts

    /** Fills the screens of joining and unlocking. */
    val enrol = Enrol(graph.session, joining, graph.lasting, network, this)

    // ---- Where to be without having pressed anything ----

    private var isOpening = true

    /**
     * Asked at the start, when somebody begins or stops working, and after a link or a screen of joining.
     *
     * @param isGone the screen that is still on the screen has nothing behind it and is over.
     */
    fun lead(isGone: Boolean = false) {
        val now = graph.session.now.value
        places.works(now.working?.vault?.person)
        val screen = (places.now.value.entry?.place as? Place.Joining)?.at.takeIf { !isOpening && !isGone }
        val here = Here(screen, places.person, isOpening)
        // The places themselves know what a person comes back to, and what must go when it is somebody else.
        val way = whereTo(now, here, LanguageChoice.chosen(app) != null, joining.offered)
        if (way is Way.Show) show(way.screen, isUsed = now.people.isNotEmpty())
        isOpening = false
    }

    private fun show(screen: EnrolDestination, isUsed: Boolean) {
        val to = Place.Joining(screen)
        if (!isUsed) {
            if (places.now.value.entry?.place != to) places.begin(to)
            return
        }
        // The lock appears by itself in front of whatever needs a PIN.
        if (places.now.value.entry == null) places.begin(Place.Forms)
        if (to != Place.Lock) places.join(screen)
    }

    /** A text with a link in it, or without one, that another app has handed over. */
    fun offer(text: String) {
        joining.offer(text)
        lead()
    }

    // ---- Joining and unlocking ----

    override fun go(to: EnrolDestination) = places.join(to)

    override fun leave() {
        val entry = places.now.value.entry ?: return
        lead(isGone = !places.leave(entry))
    }

    override fun joined(first: EnrolDestination) {
        // The screens of whoever was working here before go now, and not after the first one of the new person came.
        places.works(graph.session.now.value.working?.vault?.person)
        places.join(first)
    }

    override fun choose(language: Language) {
        looks.value = looks.value.copy(language = language)
        model.inWindow { LanguageChoice.choose(this, language) }
    }

    override fun say(words: Int) = model.say { getString(words) }

    // ---- Working ----

    override val lasting = graph.lasting
    override val work = Dispatchers.Default
    override val version = BuildConfig.VERSION_NAME
    override val looks = MutableStateFlow(looksNow())

    private fun looksNow() = Looks(
        LanguageChoice.shown(app.inAppLanguage()),
        LanguageChoice.banglaDigits(app),
        app.look.now.value
    )

    /** The language can also be changed in the settings of Android, which then makes the window anew. */
    fun windowIsNew() {
        looks.value = looksNow()
    }

    override fun change(looks: Looks) {
        val before = this.looks.value
        this.looks.value = looks
        if (looks.appearance != before.appearance) app.look.choose(looks.appearance)
        if (looks.language != before.language) choose(looks.language)
        if (looks.banglaDigits != before.banglaDigits) {
            model.inWindow { LanguageChoice.chooseDigits(this, looks.banglaDigits) }
        }
    }

    override fun go(place: WorkPlace, instead: Boolean) {
        val to = place.inTheApp()
        val from = places.now.value.entry
        when {
            to == null -> model.inWindow { openOutside(place) }
            to is Place.Joining -> places.join(to.at)
            instead && from != null -> places.instead(from, to)
            else -> places.go(to)
        }
    }

    override fun back() {
        places.back()
    }

    override fun say(text: Context.() -> String) = model.say(text)

    override fun room() = Room(app.keptBytes(), graph.phone.freeSpace())

    override suspend fun server() =
        (graph.session.now.value.working ?: throw DeviceError(DeviceError.Code.LOCKED)).vault.server()

    override fun licences() = app.licences()

    // ---- Filling in ----

    override suspend fun device() = server().device

    override fun words() = app.inAppLanguage()

    override fun toForms() = places.go(Place.Forms)

    override fun compareKeys(form: String) = go(WorkPlace.Keys(form), instead = true)

    override fun newVersion() = go(WorkPlace.NewVersion)

    /** Nothing to do: people's phones never let anybody take a picture of this window; see [MainActivity]. */
    override fun answersOnScreen(shown: Boolean) = Unit

    override fun whenShortOfMemory(forget: () -> Unit) = graph.whenShortOfMemory(forget)
}
