// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.RecordProgress
import io.github.obhijatra.app.sync.device.SyncState
import io.github.obhijatra.app.sync.device.deviceCode
import io.github.obhijatra.app.sync.device.vault.Topic
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.launch

/** So long the answer to "Send now" is news. After that the screens only say how sending goes. */
private const val NEWS_MS = 60_000L

/** What stands around the four main screens: how sending goes, "Send now", and what the office has written. */
internal class FrameHolder(private val desk: Desk) {
    /** How it ended when somebody pressed "Send now", and how sending stood at that moment. */
    private class Pressed(val error: DeviceError.Code?, val after: DeviceError.Code?)

    private val pressed = MutableStateFlow<Pressed?>(null)
    private val unread = desk.live(desk.scope, Topic.MESSAGES) { desk.vault.library.unread().size }

    private val sendNow: StateFlow<SendNow> =
        desk.state(desk.scope, SendNow(), pressed, desk.errands.running, desk.engine.state) { last, running, sync ->
            // Another try since then has ended in another way: what came of this one is no longer true.
            val news = last?.takeIf { it.after == sync.error }
            SendNow(busy = SENDING in running, finished = news != null, error = news?.error?.key)
        }

    val state: StateFlow<Frame> =
        desk.state(desk.scope, Frame(), desk.sending, sendNow, unread.shown) { sending, now, unread ->
            Frame(sending, now, unread.orNull() ?: 0)
        }

    val actions = FrameActions({ desk.host.go(it) }, ::lock, { sendNow(it) }, desk.engine::networkOpened)

    init {
        // Always up to date, because little is read for it. Whoever comes back from a form must not see for a moment
        // that everything is sent when it no longer is.
        desk.scope.launch { state.collect {} }
    }

    /** [onEnd] gets the code of what went wrong, or null. */
    fun sendNow(overMobileData: Boolean = false, onEnd: (String?) -> Unit = {}) =
        desk.errands.run(SENDING, { tell(it.deviceCode, onEnd) }) {
            pressed.value = null
            tell(desk.engine.sendNow(overMobileData).error, onEnd)
        }

    private fun tell(error: DeviceError.Code?, onEnd: (String?) -> Unit) {
        val mine = Pressed(error, desk.engine.state.value.error)
        pressed.value = mine
        onEnd(error?.key)
        desk.scope.launch {
            delay(NEWS_MS)
            pressed.compareAndSet(mine, null)
        }
    }

    /** A form that is open saves first. */
    private fun lock() = desk.errands.run("lock") { desk.session.lock() }

    companion object {
        /** The errand of sending because the person asked for it, wherever they did. */
        const val SENDING = "send"
    }
}

/** What the person can do something about: the network itself may be as good as can be. */
private val barriers = setOf(
    DeviceError.Code.LOCAL_NETWORK_CLOSED,
    DeviceError.Code.CERTIFICATE_REFUSED,
    DeviceError.Code.CERTIFICATE_UNKNOWN
)

/** How sending goes, as the screens of this module know it. */
internal fun SyncState.shown(): Sending {
    val waiting = progress.values.filter { it.state == RecordProgress.State.WAITING }
    val barrier = error?.takeIf { it in barriers }
    return Sending(
        connection = if (barrier == null) Connection.valueOf(connection.name) else Connection.OFFLINE,
        active = activity == SyncState.Activity.SENDING,
        onTheWay = progress.values.count { it.state == RecordProgress.State.SENDING },
        unsent = unsent,
        attention = attention,
        drafts = drafts,
        formsComing = formFilesMissing > 0,
        formsHeld = holdsLargeFiles && largeFormFileMissing,
        lastSync = lastSync,
        nextTry = nextTry,
        filesHeld = holdsLargeFiles && waiting.any { it.hasLargeFile },
        byHand = waiting.isNotEmpty() && waiting.all { it.byHand },
        barrier = barrier?.key
    )
}
