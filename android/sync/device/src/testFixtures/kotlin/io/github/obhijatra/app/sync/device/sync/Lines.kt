// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.sync

import io.github.obhijatra.app.core.crypto.utf8
import io.github.obhijatra.app.sync.device.phone.HttpRequest
import java.io.IOException
import java.net.URI

// What may happen between a phone and its server.

typealias Line = suspend (HttpRequest) -> Reply

/** Puts something in the way of what comes next. */
typealias Change = (next: Line) -> Line

val noNetwork: Line = { throw IOException("no connection") }

/** The answer that a server, or somebody on the way, may give at any time. */
fun answer(status: Int, body: String = "{}", headers: Map<String, String> = emptyMap()) =
    Reply(status, body.utf8(), headers)

fun always(reply: () -> Reply): Change = { _ -> { reply() } }

/** Changes requests to paths that begin with this. */
fun at(method: String, path: String, change: Change): Change = { next ->
    val changed = change(next)
    val it: Line = { r ->
        val here = r.method == method && URI(r.url).path.startsWith("/osp/v1$path")
        (if (here) changed else next)(r)
    }
    it
}

/** Does the change to the first few requests only. */
fun times(n: Int, change: Change): Change = { next ->
    val changed = change(next)
    var left = n
    val it: Line = { r -> (if (left-- > 0) changed else next)(r) }
    it
}

/** The server does its work, and the answer gets lost. */
val loseAnswer: Change = { next -> { r -> next(r).let { throw IOException("connection reset") } } }

/** Lets so many requests through, and then the connection is gone. */
fun first(n: Int): Change = { next -> times(n) { next }(noNetwork) }
