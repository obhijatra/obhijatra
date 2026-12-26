// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import io.github.obhijatra.app.sync.device.ServerFacts
import java.io.Reader
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.StateFlow

internal class AboutHolder(private val desk: Desk, scope: CoroutineScope) : WorkHolder {
    private val server = desk.glance<ServerFacts?>(scope, null) { desk.host.server() }

    val state: StateFlow<AboutState> = desk.state(
        scope,
        AboutState(desk.host.version),
        desk.session.now,
        server,
        desk.engine.state
    ) { now, server, sync ->
        AboutState(
            version = desk.host.version,
            site = now.person?.siteName.orEmpty(),
            address = server?.address.orEmpty(),
            fingerprint = server?.fingerprint.orEmpty(),
            device = server?.device.orEmpty(),
            lastSync = sync.lastSync
        )
    }

    val actions = PageActions({ desk.host.go(it) }, desk.host::back)
}

/** What has to be shown about the software of others. The texts belong to the app, not to anybody's store. */
internal class LicencesHolder(desk: Desk, scope: CoroutineScope) : WorkHolder {
    private val here = desk.live(scope) {
        desk.host.licences().flatMap { text -> text.use { paragraphs(it) } }.ifEmpty { error("no licences") }
    }
    val state: StateFlow<Loaded<List<Paragraph>>> = here.shown
    val actions = PageActions({ desk.host.go(it) }, desk.host::back, here::again)
}

/** A long licence is drawn in pieces of so many lines, so that scrolling stays smooth. */
private const val PIECE = 20

/** A line this long was broken because the sheet of paper ended there, which a phone does in other places. */
private const val FULL_LINE = 50

/**
 * Cuts a text at its empty lines. A name between two lines of "=" is a heading; other lines that are only drawn say
 * nothing on a phone.
 */
internal fun paragraphs(text: Reader): List<Paragraph> {
    val all = mutableListOf<Paragraph>()
    val lines = mutableListOf<String>()
    var ruled = false

    fun end(heading: Boolean = false) {
        lines.chunked(PIECE).mapTo(all) { Paragraph(it.flowing(), heading) }
        lines.clear()
    }
    text.forEachLine { line ->
        when {
            line.startsWith(RULE) -> {
                // What stands between two of them in one piece is the name of what follows.
                end(heading = ruled && lines.size == 1)
                ruled = !ruled
            }

            line.isBlank() || line.all { it == '-' } -> {
                end()
                ruled = false
            }

            else -> lines += line.trim()
        }
    }
    end()
    return all
}

private const val RULE = "========"

private fun List<String>.flowing() = reduceIndexed { i, text, line ->
    text + (if (this[i - 1].length < FULL_LINE) "\n" else " ") + line
}
