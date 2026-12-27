// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.sync.ItemKind
import io.github.obhijatra.app.sync.device.sync.ListItem
import io.github.obhijatra.app.sync.device.vault.Topic
import io.github.obhijatra.app.sync.device.vault.Vault
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.StateFlow

/** So many entries are drawn at first, and so many more each time the person asks for more. */
private const val FIRST = 50
private const val MORE = 200

private suspend fun Vault.listItem(id: String): ListItem =
    library.one(ItemKind.LIST, id) ?: throw DeviceError(DeviceError.Code.NOT_FOUND)

private val ListItem.shown: String get() = title.ifEmpty { name }

internal class ListsHolder(desk: Desk, scope: CoroutineScope) : WorkHolder {
    private val here = desk.live(scope, Topic.ROWS, Topic.FORMS) {
        // One after the other: to know how long a list is, the store opens the names of all its entries.
        desk.vault.library.all(ItemKind.LIST).map { SharedList(it.id, it.shown, desk.vault.rows.list(it.id).size) }
    }
    val state: StateFlow<Loaded<List<SharedList>>> = here.shown
    val actions = PageActions({ desk.host.go(it) }, desk.host::back, here::again)
}

/** The entries of one [list], as far as they were asked for. */
internal class ListHolder(desk: Desk, scope: CoroutineScope, list: String) : WorkHolder {
    private data class Asked(val text: String = "", val most: Int = FIRST)

    @Volatile
    private var asked = Asked()

    private val here = desk.live(scope, Topic.ROWS) {
        val item = desk.vault.listItem(list)
        val entries = desk.vault.rows.list(list)
        val (text, most) = asked
        // How many there are is said of what was looked for, and not of the whole list.
        val found = entries.find(text, Int.MAX_VALUE)
        val shown = found.take(most).map { EntryItem(it.uuid, it.label) }
        ListPage(list, item.shown, found.size, shown, more = found.size > most, text)
    }
    val state: StateFlow<Loaded<ListPage>> = here.shown

    val actions = ListActions(
        go = { desk.host.go(it) },
        back = desk.host::back,
        search = { ask(Asked(it.trim())) },
        more = { ask(asked.copy(most = asked.most + MORE)) },
        retry = here::again
    )

    private fun ask(new: Asked) {
        if (new.text == asked.text && new.most <= asked.most) return
        asked = new
        here.again()
    }
}

/** One entry of a list with everything that is known about it. */
internal class EntryHolder(desk: Desk, scope: CoroutineScope, list: String, row: String) : WorkHolder {
    private val here = desk.live(scope, Topic.ROWS) {
        val item = desk.vault.listItem(list)
        val entry = desk.vault.rows.row(list, row) ?: throw DeviceError(DeviceError.Code.NOT_FOUND)
        // The list decides the order. What it does not name comes after that.
        val names = (item.properties + entry.data.keys).distinct()
        EntryPage(entry.label, names.map { it to entry.data[it].orEmpty() }, changedHere = entry.version > entry.trunk)
    }
    val state: StateFlow<Loaded<EntryPage>> = here.shown
    val actions = PageActions({ desk.host.go(it) }, desk.host::back, here::again)
}
