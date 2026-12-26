// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.places

import io.github.obhijatra.app.feature.enrol.EnrolDestination
import io.github.obhijatra.app.feature.work.WorkPlace.Main
import kotlin.coroutines.CoroutineContext
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow

/**
 * Where the person is, and where "back" leads.
 *
 * At the bottom are the four places at the foot of the screen. They stay as they are while somebody works, so that
 * nothing begins anew when the person changes between them; from the other three "back" leads to the forms. Above them
 * is what was gone to since. As long as nobody is working, the question for the PIN stands in place of all this,
 * except for joining a server, and what is behind it cannot be reached. Whoever unlocks the app is where they were;
 * somebody else begins at the forms.
 *
 * It outlives the activity, and what [toText] gives outlives the app. Only for the main thread.
 *
 * @param context where the holders of the screens work.
 */
class Places(private val context: CoroutineContext, saved: String? = null) {
    /**
     * @property entry what is on the screen; null as long as nothing has begun.
     * @property isForward whether the person has just gone further, rather than back.
     * @property keys of all entries that there are, those behind this one included.
     */
    data class Now(
        val entry: Entry? = null,
        val mayGoBack: Boolean = false,
        val isForward: Boolean = true,
        val keys: Set<String> = emptySet()
    )

    /** False as long as nobody uses this phone: then there is nothing below [above], not even the lock. */
    private var isUsed = false

    /** Whose places these are: the ID of their store. Null also when nobody has entered a PIN yet. */
    private var person: String? = null
    private var tab = Main.FORMS
    private val tabs = HashMap<Main, Entry>()

    /** In the order in which the person went there. */
    private var above = emptyList<Entry>()
    private var lock: Entry? = null
    private var count = 0

    private val state = MutableStateFlow(Now())
    val now: StateFlow<Now> = state.asStateFlow()

    /** From unlocking to locking: for what several places share. Null while nobody is working. */
    var working: Stay? = null
        private set

    init {
        saved?.let(::read)
    }

    // ---- Who is working ----

    /** Who is working from now on, by the ID of their store; null once the app is locked. */
    fun works(who: String?) {
        if (who == person && working != null) return
        if (who == null) {
            if (working == null) return
            // The keys are gone, so whatever has read the store must be forgotten.
            for ((key, entry) in tabs) tabs[key] = entry.anew()
            above = above.map { if (it.place.isOpen) it else it.anew() }
        } else if (who != person) {
            forget()
            person = who
            isUsed = true
        }
        working?.end()
        working = if (who == null) null else Stay(context)
        show(isForward = true)
    }

    /** Nothing of one person may still be there when somebody else is working. */
    private fun forget() {
        tabs.values.forEach { it.stay.end() }
        tabs.clear()
        tab = Main.FORMS
        above = above.filter { entry -> entry.place.isOpen.also { if (!it) entry.stay.end() } }
    }

    // ---- Going somewhere ----

    /**
     * Leaves everything and begins here. From a place that is [open][Place.isOpen], "back" then leads out of the app
     * if nobody is working, because nobody uses this phone; from any other it leads to the forms, or to the lock.
     *
     * After a new start of the app only for as long as [now] has no entry: otherwise the person comes back to where
     * they were.
     */
    fun begin(at: Place) {
        end(above)
        above = emptyList()
        isUsed = working != null || !at.isOpen
        if (!isUsed) {
            forget()
            person = null
        }
        tab = at.tab ?: Main.FORMS
        if (at.tab == null) above = listOf(entry(at))
        show(isForward = true)
    }

    /** Goes to a place. Pressing twice goes there once, and to a place that is open already it goes back. */
    fun go(to: Place) {
        val next = to.tab
        val open = above.indexOfFirst { it.place == to }
        when {
            next != null -> {
                end(above)
                above = emptyList()
                tab = next
            }

            open >= 0 -> {
                end(above.drop(open + 1))
                above = above.take(open + 1)
            }

            else -> above = above + entry(to)
        }
        show(isForward = open < 0)
    }

    /**
     * Shows a screen of joining: in place of the one that is shown, or in front of everything else, which stays as it
     * is. Those screens know themselves which of them "back" leads to.
     */
    fun join(at: EnrolDestination) {
        val to = Place.Joining(at)
        val top = now.value.entry
        when {
            top?.place == to -> return
            top?.place is Place.Joining && above.lastOrNull()?.key == top.key -> instead(top, to)
            else -> go(to)
        }
    }

    /**
     * Goes on from [from] to a place that takes its place, always as a new one: from a record that is finished to the
     * next of the same form. Does nothing if the person has left [from] already.
     */
    fun instead(from: Entry, to: Place) {
        val at = above.indexOfFirst { it.key == from.key }
        if (at < 0) return
        end(above.drop(at))
        above = above.take(at) + entry(to)
        show(isForward = true)
    }

    /**
     * Leaves [from]. False if the person has done so already, or if there is nothing behind it: then something else has
     * to [begin].
     */
    fun leave(from: Entry): Boolean {
        if (now.value.entry?.key != from.key || !now.value.mayGoBack) return false
        if (above.isEmpty()) {
            tab = Main.FORMS
        } else {
            above.last().stay.end()
            above = above.dropLast(1)
        }
        show(isForward = false)
        return true
    }

    /** What the "back" of the phone does. */
    fun back(): Boolean = now.value.entry?.let(::leave) ?: false

    /**
     * Gives the place another name without leaving it. A form that is filled in anew becomes a draft with its first
     * answer; without this it would be begun once more after the app was locked or ended.
     */
    fun became(entry: Entry, place: Place) {
        above = above.map { if (it.key == entry.key) Entry(it.key, place, it.stay) else it }
        show(state.value.isForward)
    }

    private fun entry(place: Place) = Entry("${++count}", place, Stay(context))

    private fun Entry.anew(): Entry {
        stay.end()
        return Entry(key, place, Stay(context))
    }

    private fun end(entries: List<Entry>) = entries.forEach { it.stay.end() }

    private fun show(isForward: Boolean) {
        val top = above.lastOrNull() ?: person?.let { at(tab, it) }
        val isShown = top != null && (top.place.isOpen || working != null)
        if (isShown) {
            lock?.stay?.end()
            lock = null
        } else if (lock == null) {
            lock = Entry("lock", Place.Lock, Stay(context))
        }
        val behind = above.size - 1 + if (isUsed) 1 else 0
        state.value = Now(
            entry = if (isShown) top else lock,
            mayGoBack = isShown && (behind > 0 || (above.isEmpty() && tab != Main.FORMS)),
            isForward = isForward,
            keys = (tabs.values + above + listOfNotNull(lock)).mapTo(HashSet()) { it.key }
        )
    }

    /** Where a list was moved to belongs to one person, so their ID is in the key. */
    private fun at(tab: Main, person: String) =
        tabs.getOrPut(tab) { Entry("$tab $person", Place.Working(tab), Stay(context)) }

    // ---- After the app was ended ----

    /** Everything that is needed to be here again, as IDs. Null if there is nothing to come back to. */
    fun toText(): String? {
        val who = person ?: return null
        val lines = above.mapNotNull { entry -> entry.place.toLine()?.let { "${entry.key} $it" } }
        return (listOf(who, Place.Working(tab).toLine(), "$count") + lines).joinToString("\n")
    }

    private fun read(text: String) {
        val lines = text.lines()
        val entries = lines.drop(3).map { line ->
            Entry(line.substringBefore(' '), placeOf(line.substringAfter(' ')) ?: return, Stay(context))
        }
        // Android has kept something for the keys of places that are not come back to as well.
        count = lines.getOrNull(2)?.toIntOrNull() ?: return
        tab = lines.getOrNull(1)?.let(::placeOf)?.tab ?: return
        above = entries
        person = lines.first()
        isUsed = true
        show(isForward = true)
    }
}
