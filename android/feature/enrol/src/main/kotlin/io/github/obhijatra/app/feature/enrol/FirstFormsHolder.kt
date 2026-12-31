// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.Session
import io.github.obhijatra.app.sync.device.SyncEngine
import io.github.obhijatra.app.sync.device.SyncState
import io.github.obhijatra.app.sync.device.phone.NetworkFacts
import io.github.obhijatra.app.sync.device.stability.Connection
import io.github.obhijatra.app.sync.device.sync.ItemKind
import io.github.obhijatra.app.sync.device.vault.FormSummary
import io.github.obhijatra.app.sync.device.vault.Topic
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.filter
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/**
 * Fills [FirstFormsScreen] for the person who is working with [engine].
 *
 * @param network what the phone says about its connection.
 */
class FirstFormsHolder(
    session: Session,
    private val engine: SyncEngine,
    joining: Joining,
    network: StateFlow<NetworkFacts>,
    private val scope: CoroutineScope,
    private val host: EnrolHost
) : FirstFormsActions {
    private data class Known(
        /** Null before the server has said what there is. */
        val forms: List<FormSummary>? = null,
        val looking: Boolean = false,
        /** The store could not be read. */
        val problem: String? = null
    )

    private val known = MutableStateFlow(Known())
    private val name = session.now.value.person?.name.orEmpty()
    private val step = (joining.steps ?: if (session.now.value.people.size > 1) WITHOUT_LANGUAGE else WITH_LANGUAGE)
        .let { Step(it, it) }

    val state: StateFlow<FirstFormsState> = combine(known, engine.state, network, ::shown)
        .stateIn(scope, SharingStarted.Eagerly, shown(known.value, engine.state.value, network.value))

    init {
        scope.launch {
            readAgainAfter(engine.vault.news.filter { topics -> topics.any { it in SHOWN } }) { read() }
        }
    }

    private suspend fun read() {
        val library = engine.vault.library
        val problem = problemOf {
            val forms = if (library.all(ItemKind.SITE).isEmpty()) null else library.forms()
            known.update { it.copy(forms = forms) }
        }
        known.update { it.copy(problem = problem.toShow) }
    }

    private fun shown(k: Known, sync: SyncState, network: NetworkFacts): FirstFormsState {
        val whole = k.forms.orEmpty().sumOf(::sizeOf)
        // Without a connection there is a page of its own, which says what comes next.
        val problem = sync.error.takeIf { it != Code.NO_CONNECTION && it != Code.LOCKED }
        return FirstFormsState(
            step = step,
            name = name,
            forms = k.forms?.map {
                val isHeld = sync.holdsLargeFiles && it.lacksLargeFile
                ComingForm(it.item.name, it.ready != null, it.missing, it.item.titles, isHeld)
            },
            fetched = whole - k.forms.orEmpty().sumOf { it.missing },
            whole = whole,
            offline = network.offline || sync.connection == Connection.OFFLINE,
            metered = network.metered,
            looking = k.looking,
            problem = k.problem ?: problem?.key
        )
    }

    /** Bytes of all files that a form needs. A file of two forms counts twice, both here and among the missing. */
    private fun sizeOf(form: FormSummary): Long =
        form.item.xform.size + form.item.attachments.sumOf { it.file?.size ?: 0 }

    override fun goToForms() = host.leave()

    override fun lookNow() = look()

    override fun fetchOverMobileData() = look(overMobileData = true)

    private fun look(overMobileData: Boolean = false) {
        if (known.value.looking) return
        known.update { it.copy(looking = true) }
        scope.launch {
            val problem = problemOf { engine.sendNow(overMobileData) }
            known.update { it.copy(looking = false, problem = problem.toShow) }
        }
    }

    private companion object {
        /** A form is ready when its files are here and its lists are complete. */
        val SHOWN = setOf(Topic.FORMS, Topic.ROWS, Topic.SETTINGS)
    }
}
