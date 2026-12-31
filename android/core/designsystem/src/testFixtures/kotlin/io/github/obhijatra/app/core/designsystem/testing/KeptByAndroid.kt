// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem.testing

import android.os.Bundle
import android.util.SparseArray
import android.view.AbsSavedState
import androidx.activity.ComponentActivity
import androidx.compose.runtime.State
import androidx.lifecycle.LifecycleRegistry
import androidx.test.platform.app.InstrumentationRegistry
import java.util.UUID

/**
 * Everything that Android would keep of this window if it ended the app now, dialogs and sheets included. Android
 * holds it outside the encrypted store, so nothing that came from an answer may be in it. For the main thread.
 */
fun ComponentActivity.keptByAndroid(): List<Any> {
    val kept = Bundle()
    val before = lifecycle.currentState
    InstrumentationRegistry.getInstrumentation().callActivityOnSaveInstanceState(this, kept)
    // A window that has saved its state counts as stopped. This one goes on.
    (lifecycle as LifecycleRegistry).currentState = before
    return everythingIn(kept)
}

/** All texts, numbers and so on in what Android has [kept], however deep they lie. */
fun everythingIn(kept: Any?): List<Any> = when (kept) {
    null, is AbsSavedState -> emptyList()

    is Bundle -> kept.keySet().flatMap {
        @Suppress("DEPRECATION")
        listOf(it) + everythingIn(kept.get(it))
    }

    is State<*> -> everythingIn(kept.value)

    is Map<*, *> -> kept.flatMap { everythingIn(it.key) + everythingIn(it.value) }

    is Iterable<*> -> kept.flatMap(::everythingIn)

    is Array<*> -> kept.flatMap(::everythingIn)

    is SparseArray<*> -> (0 until kept.size()).flatMap { everythingIn(kept.valueAt(it)) }

    is IntArray -> kept.toList()

    is CharSequence, is Number, is Boolean, is Enum<*>, is UUID -> listOf(kept)

    // Neither is meant for others, so they are known only by their names.
    else -> when (val name = kept.javaClass.name) {
        // In this Compose hands over what one window saves.
        "androidx.compose.ui.platform.ParcelableMapHolder" ->
            everythingIn(kept.javaClass.getMethod("getMap").invoke(kept))

        // Android's own fragments, of which the app has none.
        "android.app.FragmentManagerState" -> emptyList()

        else -> throw AssertionError("Nobody has looked yet at what a $name holds")
    }
}

/**
 * Fails if one of these [answers] is among what Android has [kept]: a number as itself, and a text also as a part of
 * another one. Choose texts that are in nothing else.
 */
fun assertNotKept(kept: List<Any>, vararg answers: Any) {
    if (kept.isEmpty()) throw AssertionError("Nothing at all was kept, so this proves nothing")
    val found = answers.filter { answer ->
        kept.any { if (answer is Number) "$it" == "$answer" else "$it".contains("$answer", ignoreCase = true) }
    }
    if (found.isNotEmpty()) {
        throw AssertionError("Android would keep these answers outside the store: $found. `retain` them instead.")
    }
}
