// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/** What the person can set. How the app looks belongs to the phone, everything else to their store. */
internal class SettingsHolder(private val desk: Desk, scope: CoroutineScope) : WorkHolder {
    /** What was pressed here: a switch does not wait for the disk. Null where nothing was. */
    private data class Wishes(val swipe: Boolean? = null, val wifiOnly: Boolean? = null)

    private val wishes = MutableStateFlow(Wishes())
    private val problem = MutableStateFlow<String?>(null)
    private val storing = Mutex()

    val state: StateFlow<SettingsState> = desk.state(
        scope,
        SettingsState(desk.host.looks.value.language),
        desk.host.looks,
        desk.rules.shown,
        desk.room,
        wishes,
        problem,
        ::shown
    )

    val actions = SettingsActions(
        go = { desk.host.go(it) },
        back = desk.host::back,
        language = { change { copy(language = it) } },
        banglaDigits = { change { copy(banglaDigits = it) } },
        appearance = { change { copy(appearance = it) } },
        swipe = { on -> keep({ it.copy(swipe = on) }) { desk.vault.library.setSetting(SWIPE, on.toString()) } },
        wifiOnly = { on -> keep({ it.copy(wifiOnly = on) }) { desk.vault.setWifiOnly(on) } }
    )

    private fun shown(
        looks: Looks,
        rules: Loaded<Rules>,
        room: Room?,
        wishes: Wishes,
        problem: String?
    ): SettingsState {
        val known = rules.orNull()
        return SettingsState(
            language = looks.language,
            banglaDigits = looks.banglaDigits,
            appearance = looks.appearance,
            swipe = wishes.swipe ?: known?.swipe ?: false,
            wifiOnly = wishes.wifiOnly ?: known?.wifiOnly ?: false,
            wifiForced = known?.policy?.wifiOnly ?: false,
            lockAfterMinutes = known?.policy?.run { maxOf(1, lockAfterSeconds / 60) } ?: 15,
            usedBytes = room?.used,
            freeBytes = room?.free,
            problem = problem ?: (rules as? Loaded.Failed)?.code
        )
    }

    private fun change(new: Looks.() -> Looks) = desk.host.run { change(looks.value.new()) }

    /** One after the other, so that the last press counts, however quickly they follow each other. */
    private fun keep(wish: (Wishes) -> Wishes, store: suspend () -> Unit) {
        wishes.update(wish)
        problem.value = null
        desk.errands.run(Any(), ::failed) { storing.withLock { store() } }
    }

    private fun failed(e: Exception) {
        // Shows again what is really kept.
        wishes.value = Wishes()
        problem.value = e.code
        desk.rules.again()
    }
}
