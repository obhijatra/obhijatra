// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import io.github.obhijatra.app.sync.device.Session
import io.github.obhijatra.app.sync.device.phone.NetworkFacts
import kotlin.time.TimeSource
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.StateFlow

/**
 * The screens of this module, filled from the store and the server. One for the whole app.
 *
 * @param app lives as long as the app does. One thing that fails there must not end the others: it needs a
 * SupervisorJob.
 */
class Enrol(
    private val session: Session,
    private val joining: Joining,
    private val app: CoroutineScope,
    private val network: StateFlow<NetworkFacts>,
    private val host: EnrolHost,
    private val time: TimeSource.WithComparableMarks = TimeSource.Monotonic
) {
    /**
     * Fills a screen for as long as [scope] lives, on whose thread the app draws, and gives back what shows it. Keep
     * that as long as the screen is open: turning the phone must not ask a server again or forget half a PIN. When
     * the store locks, end the scope of what [needs a PIN][EnrolDestination.needsPin], and open it again afterwards.
     */
    fun open(to: EnrolDestination, scope: CoroutineScope): @Composable () -> Unit {
        val holder = fill(to, scope)
        return { Filled(holder) }
    }

    /** Null for a screen of somebody who is working, when nobody is. */
    internal fun fill(to: EnrolDestination, scope: CoroutineScope): Any? {
        val engine = session.now.value.working
        return when (to) {
            EnrolDestination.ChooseLanguage -> LanguageHolder(joining, host)

            EnrolDestination.Join -> JoinHolder(session, joining, scope, host)

            EnrolDestination.Scan -> ScanHolder(session, joining, scope, host)

            EnrolDestination.TypeCode -> JoinTypeHolder(session, joining, host)

            EnrolDestination.CheckServer -> JoinCheckHolder(session, joining, scope, host, time)

            EnrolDestination.ChoosePin -> ChoosePinHolder(session, joining, scope, app, host)

            EnrolDestination.Unlock -> UnlockHolder(session, scope, app, host, time)

            EnrolDestination.Earlier -> engine?.let { EarlierHolder(session, it, scope, app, host) }

            EnrolDestination.FirstForms ->
                engine?.let { FirstFormsHolder(session, it, joining, network, scope, host) }
        }
    }
}

@Composable
internal fun Filled(holder: Any?) {
    when (holder) {
        is LanguageHolder -> LanguageScreen(holder::choose)
        is JoinHolder -> JoinScreen(holder.state.now(), holder)
        is ScanHolder -> ScanScreen(holder.state.now(), holder)
        is JoinTypeHolder -> JoinTypeScreen(holder.state.now(), holder)
        is JoinCheckHolder -> JoinCheckScreen(holder.state.now(), holder)
        is ChoosePinHolder -> ChoosePinScreen(holder.state.now(), holder)
        is EarlierHolder -> EarlierScreen(holder.state.now(), holder)
        is FirstFormsHolder -> FirstFormsScreen(holder.state.now(), holder)
        is UnlockHolder -> UnlockScreen(holder.state.now(), holder)
    }
}

@Composable
private fun <T> StateFlow<T>.now(): T {
    val now by collectAsStateWithLifecycle()
    return now
}
