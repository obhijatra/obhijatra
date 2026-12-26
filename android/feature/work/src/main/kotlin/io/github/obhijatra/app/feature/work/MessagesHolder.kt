// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.sync.ItemKind
import io.github.obhijatra.app.sync.device.sync.MessageItem as Message
import io.github.obhijatra.app.sync.device.vault.Topic
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.StateFlow

/** What the office has written, with the newest first. */
internal class MessagesHolder(desk: Desk, scope: CoroutineScope) : WorkHolder {
    private val library = desk.vault.library

    private val here = desk.live(scope, Topic.MESSAGES) {
        val unread = library.unread()
        library.all(ItemKind.MESSAGE).sortedByDescending { it.at }.map { it.shown(unread = it.id in unread) }
    }
    val state: StateFlow<Loaded<List<MessageItem>>> = here.shown
    val actions = PageActions({ desk.host.go(it) }, desk.host::back, here::again)
}

/** One [message]. Whoever has it on the screen has read it. */
internal class MessageHolder(desk: Desk, scope: CoroutineScope, message: String) : WorkHolder {
    private val library = desk.vault.library

    private val here = desk.live(scope, Topic.MESSAGES) {
        val here = library.one(ItemKind.MESSAGE, message) ?: throw DeviceError(DeviceError.Code.NOT_FOUND)
        try {
            if (message in library.unread()) library.markRead(message)
        } catch (_: DeviceError) {
            // It can be read all the same, for example when the disk is full. It goes on being called new.
        }
        here.shown(unread = false)
    }
    val state: StateFlow<Loaded<MessageItem>> = here.shown
    val actions = PageActions({ desk.host.go(it) }, desk.host::back, here::again)
}

private fun Message.shown(unread: Boolean) = MessageItem(id, title, from, at, unread, body)
