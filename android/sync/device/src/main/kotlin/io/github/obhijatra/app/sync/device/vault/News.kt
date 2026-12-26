// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.sync.device.vault

import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.flow
import kotlinx.coroutines.flow.update

/**
 * What screens can watch. Each names a part of the store that has changed. [OUTBOX] says that there is
 * something new to send; progress in sending is only [RECORDS].
 */
enum class Topic { RECORDS, OUTBOX, FORMS, ROWS, MESSAGES, SETTINGS, LOCK, PEOPLE }

/** Tells who listens what has changed. Whoever is slow gets several changes in one, and misses none. */
internal class News {
    private val counts = MutableStateFlow(emptyMap<Topic, Long>())

    /** What has changed since the collector began, or since it looked last. */
    val topics: Flow<Set<Topic>> = flow {
        var seen = counts.value
        counts.collect { now ->
            val changed = now.keys.filterTo(mutableSetOf()) { now[it] != seen[it] }
            seen = now
            if (changed.isNotEmpty()) emit(changed)
        }
    }

    fun tell(vararg topics: Topic) = counts.update { old -> old + topics.associateWith { (old[it] ?: 0) + 1 } }
}
