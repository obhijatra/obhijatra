// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import io.github.obhijatra.app.feature.work.Desk
import io.github.obhijatra.app.fill.FillHolder
import io.github.obhijatra.app.fill.FillStage
import io.github.obhijatra.app.places.Places
import io.github.obhijatra.app.places.Stay
import io.github.obhijatra.app.sync.device.Session
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.isActive
import org.robolectric.util.ReflectionHelpers

/** Goes with a failure, for its words alone. */
internal class Told(words: String) : Exception(words, null, false, false)

/**
 * What a test that waited in vain can tell about the reason. Once in many cold starts the first screen has stayed
 * without its forms, and nobody could make that happen again: so the next time has to tell enough by itself.
 */
internal fun whatEveryThreadDoes() = Told(
    Thread.getAllStackTraces().entries.sortedBy { it.key.name }.joinToString("\n", "What every thread does:\n") {
        val (thread, calls) = it
        "${thread.name}: ${thread.state}${calls.joinToString("") { call -> "\n    $call" }}"
    }
)

/** Where the lists of the first screen are on their way from the store to the screen. */
internal fun howTheListsStand(session: Session, places: Places) = Told(
    buildList {
        val working = session.now.value.working
        add("How the lists stand:")
        add("somebody works: ${working != null}, the store is open: ${working?.vault?.unlocked?.value}")
        add("while somebody works: ${places.working?.let(::lives)}")
        for (desk in places.working.kept().filterIsInstance<Desk>()) {
            for (name in listOf("forms", "records")) add("$name: ${desk.tell(name, ::live)}")
        }
        val entry = places.now.value.entry
        add("at ${entry?.place}: ${entry?.stay?.let(::lives)}")
        for (held in entry?.stay.kept()) {
            for (name in listOf("page", "state")) add("$name: ${held.tell("holder") { it.tell(name, ::shown) }}")
        }
    }.joinToString("\n")
)

/** Everything that was entered in the form on the screen is in the store, as it is on a phone a moment later. */
internal fun isStored(places: Places): Boolean {
    val filling = places.now.value.entry?.stay.kept().filterIsInstance<FillHolder>().singleOrNull()
    val form = (filling?.stage?.value as? FillStage.Open)?.form ?: return true
    val save = ReflectionHelpers.getField<Any>(form, "save")
    return ReflectionHelpers.getField<Int>(save, "written") == ReflectionHelpers.getField<Int>(save, "changes")
}

private fun lives(stay: Stay) = if (stay.scope.isActive) "goes on" else "has ended"

private fun Stay?.kept(): Collection<Any> =
    this?.let { ReflectionHelpers.getField<Map<*, Any>>(it, "kept").values }.orEmpty()

/** The modules below keep these to themselves, and nothing is opened up for a test. */
private fun Any.tell(name: String, what: (Any) -> String): String = try {
    what(ReflectionHelpers.getField(this, name))
} catch (e: RuntimeException) {
    "not to be read here ($e)"
}

/** Something that is read from the store. */
private fun live(it: Any): String = listOf("here" to ::shown, "reasons" to ::value, "done" to Any::toString)
    .joinToString { (name, what) -> "$name ${it.tell(name, what)}" }

private fun value(it: Any): String = "${(it as StateFlow<*>).value}"

/** Only what kind of thing it is, and how many look at it. */
private fun shown(it: Any): String {
    val flow = it as? MutableStateFlow<*> ?: ReflectionHelpers.getField<MutableStateFlow<*>>(it, "\$\$delegate_0")
    return "${flow.value?.javaClass?.simpleName} for ${flow.subscriptionCount.value}"
}
