// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.background

import android.content.Context
import android.net.NetworkCapabilities
import android.net.NetworkRequest
import android.os.Build
import androidx.work.BackoffPolicy
import androidx.work.Constraints
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.ExistingWorkPolicy
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequest
import androidx.work.OneTimeWorkRequestBuilder
import androidx.work.OutOfQuotaPolicy
import androidx.work.PeriodicWorkRequest
import androidx.work.PeriodicWorkRequestBuilder
import androidx.work.WorkManager
import androidx.work.await
import androidx.work.workDataOf
import io.github.obhijatra.app.sync.device.Device
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.RecordProgress
import io.github.obhijatra.app.sync.device.SyncState
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.flatMapLatest
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch

/**
 * Asks Android to let the app send while nobody looks at it: once after it was closed with something waiting, and
 * every few hours, when it also hears what is new. Android chooses the moment, and wakes the app after a restart of
 * the phone too. While the app is open it sends by itself and needs none of this.
 */
class BackgroundSending(private val context: Context, private val scope: CoroutineScope) {
    private val isWatching = AtomicBoolean()

    @Volatile
    private var isWaiting = false

    /** Follows what is waiting on this phone, for everyone who uses it. Once more does no harm. */
    internal fun watch(device: Device) {
        if (!isWatching.compareAndSet(false, true)) return
        scope.launch { device.people.map { it.isNotEmpty() }.distinctUntilChanged().collect(::regularly) }
        scope.launch {
            waiting(device).distinctUntilChanged().collect { now ->
                isWaiting = now
                // In case the app does not live long enough to send it, and not even to say that it is being closed.
                if (now) once(ExistingWorkPolicy.KEEP, oneTime(isUrgent = false))
            }
        }
    }

    /** The app has left the screen, and Android may end it at any time from now on. */
    fun appLeft() {
        if (!isWaiting) return
        scope.launch { once(ExistingWorkPolicy.REPLACE, oneTime(isUrgent = true)) }
    }

    @OptIn(ExperimentalCoroutinesApi::class)
    private fun waiting(device: Device): Flow<Boolean> =
        device.people.map { all -> all.map { it.id } }.distinctUntilChanged().flatMapLatest { all ->
            val states = all.mapNotNull { engineOf(device, it)?.state }
            if (states.isEmpty()) flowOf(false) else combine(states) { now -> now.any(::canGoByItself) }
        }

    private suspend fun engineOf(device: Device, person: String) = try {
        device.engine(person)
    } catch (_: DeviceError) {
        // Removed at this moment.
        null
    }

    private fun canGoByItself(state: SyncState) =
        state.progress.values.any { it.state != RecordProgress.State.ATTENTION && !it.byHand }

    private fun once(policy: ExistingWorkPolicy, work: OneTimeWorkRequest) {
        WorkManager.getInstance(context).enqueueUniqueWork(ONCE, policy, work)
    }

    /** Only large files are left, which are not to go over a metered network. They go when the phone finds another. */
    internal suspend fun whenOnWifi() {
        WorkManager.getInstance(context).enqueueUniqueWork(ON_WIFI, ExistingWorkPolicy.KEEP, wifi()).await()
    }

    /** What is asked for says nothing about people or records: Android writes it down unsealed. */
    internal fun oneTime(isUrgent: Boolean): OneTimeWorkRequest {
        val work = OneTimeWorkRequestBuilder<SendingWorker>()
            .setConstraints(needing(NetworkType.CONNECTED).build())
            .setBackoffCriteria(BackoffPolicy.EXPONENTIAL, FIRST_WAIT_MINUTES, TimeUnit.MINUTES)
        when {
            !isUrgent -> work.setInitialDelay(LATER_MINUTES, TimeUnit.MINUTES)

            // Older phones would have to show a notification for this.
            Build.VERSION.SDK_INT >= Build.VERSION_CODES.S ->
                work.setExpedited(OutOfQuotaPolicy.RUN_AS_NON_EXPEDITED_WORK_REQUEST)
        }
        return work.build()
    }

    internal fun wifi(): OneTimeWorkRequest = OneTimeWorkRequestBuilder<SendingWorker>()
        .setConstraints(needing(NetworkType.UNMETERED).build())
        .setBackoffCriteria(BackoffPolicy.EXPONENTIAL, FIRST_WAIT_MINUTES, TimeUnit.MINUTES)
        .setInputData(workDataOf(SendingWorker.IS_ON_WIFI to true))
        .build()

    internal fun periodic(): PeriodicWorkRequest =
        PeriodicWorkRequestBuilder<SendingWorker>(EVERY_HOURS, TimeUnit.HOURS)
            .setConstraints(needing(NetworkType.CONNECTED).setRequiresBatteryNotLow(true).build())
            .setInputData(workDataOf(SendingWorker.IS_REGULAR to true))
            .build()

    /**
     * WorkManager by itself would ask for a network from which Android reaches the internet. An office with only the
     * organisation's server has none, and the app finds out by itself whether it reaches the server. A plain request,
     * on the other hand, would refuse a VPN.
     */
    private fun needing(network: NetworkType): Constraints.Builder {
        val request = NetworkRequest.Builder()
            .addCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET)
            .removeCapability(NetworkCapabilities.NET_CAPABILITY_NOT_VPN)
        if (network == NetworkType.UNMETERED) request.addCapability(NetworkCapabilities.NET_CAPABILITY_NOT_METERED)
        return Constraints.Builder().setRequiredNetworkRequest(request.build(), network)
    }

    /** Only while somebody uses this phone: otherwise there is nobody to send for, and no server to ask. */
    private fun regularly(isUsed: Boolean) {
        val manager = WorkManager.getInstance(context)
        if (!isUsed) {
            manager.cancelUniqueWork(REGULARLY)
            return
        }
        // A new version of the app may ask for something else than the one before.
        manager.enqueueUniquePeriodicWork(REGULARLY, ExistingPeriodicWorkPolicy.UPDATE, periodic())
    }

    internal companion object {
        const val ONCE = "send"
        const val ON_WIFI = "send over Wi-Fi"
        const val REGULARLY = "send regularly"
        const val EVERY_HOURS = 4L

        /** Doubles after every try, up to five hours. */
        const val FIRST_WAIT_MINUTES = 2L
        const val LATER_MINUTES = 10L
    }
}
