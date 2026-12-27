// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.background

import android.net.NetworkCapabilities.NET_CAPABILITY_INTERNET
import android.net.NetworkCapabilities.NET_CAPABILITY_NOT_METERED
import android.net.NetworkCapabilities.NET_CAPABILITY_NOT_VPN
import android.net.NetworkCapabilities.NET_CAPABILITY_VALIDATED
import androidx.test.core.app.ApplicationProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.work.BackoffPolicy
import androidx.work.ListenableWorker.Result
import androidx.work.WorkInfo
import androidx.work.WorkManager
import androidx.work.testing.TestListenableWorkerBuilder
import androidx.work.testing.WorkManagerTestInitHelper
import androidx.work.workDataOf
import io.github.obhijatra.app.MadeUpObhijatra
import io.github.obhijatra.app.Opening
import io.github.obhijatra.app.sync.device.SyncEngine
import io.github.obhijatra.app.sync.device.phone.NetworkFacts
import io.github.obhijatra.app.sync.device.sync.noNetwork
import io.github.obhijatra.app.sync.device.vault.addFile
import io.github.obhijatra.app.sync.device.vault.newDraft
import java.util.concurrent.TimeUnit
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.annotation.Config

@RunWith(AndroidJUnit4::class)
@Config(sdk = [36], application = MadeUpObhijatra::class)
class BackgroundSendingTest {
    private val app: MadeUpObhijatra = ApplicationProvider.getApplicationContext()
    private val manager = WorkManager.getInstance(app)
    private val once get() = workOf(BackgroundSending.ONCE)
    private val onWifi get() = workOf(BackgroundSending.ON_WIFI)
    private val regular get() = workOf(BackgroundSending.REGULARLY)
    private val received get() = app.below.server.packages.records.size

    private fun workOf(name: String): WorkInfo? =
        manager.getWorkInfosForUniqueWork(name).get().singleOrNull { !it.state.isFinished }

    private fun open() {
        app.open()
        app.until("the app has started") { app.opening.value is Opening.Done }
    }

    private fun join(): SyncEngine = app.run { app.below.join() }

    /** Fills in a form while there is no connection. */
    private fun finishOffline(engine: SyncEngine, change: String = "{}") {
        app.below.server.addForm("form-1", change)
        app.run {
            engine.sendNow()
            app.below.line = noNetwork
            engine.finalise(engine.vault.newDraft("form-1", "form-1-v1"))
        }
    }

    private fun work(regular: Boolean = false, onWifi: Boolean = false): Result {
        val input = workDataOf(SendingWorker.IS_REGULAR to regular, SendingWorker.IS_ON_WIFI to onWifi)
        val worker = TestListenableWorkerBuilder<SendingWorker>(app).setInputData(input).build()
        return app.run { worker.doWork() }
    }

    /**
     * Not for the internet that Android has reached itself: the server may stand in an office without any. Nor may a
     * VPN stand in the way.
     */
    private fun assertAsksFor(work: WorkInfo, vararg what: Int) {
        val request = work.constraints.requiredNetworkRequest!!
        val all = listOf(
            NET_CAPABILITY_INTERNET,
            NET_CAPABILITY_NOT_METERED,
            NET_CAPABILITY_VALIDATED,
            NET_CAPABILITY_NOT_VPN
        )
        assertEquals(what.toList(), all.filter(request::hasCapability))
    }

    @Test
    fun aPhoneThatNobodyUsesIsLeftInPeace() {
        open()
        app.background.appLeft()
        app.later()
        assertNull(once)
        assertNull(regular)
    }

    @Test
    fun looksForNewsEveryFourHoursWhileSomebodyUsesThePhone() {
        open()
        join()
        app.until("it is asked for") { regular != null }
        val work = regular!!
        assertEquals(TimeUnit.HOURS.toMillis(4), work.periodicityInfo?.repeatIntervalMillis)
        assertAsksFor(work, NET_CAPABILITY_INTERNET)
        assertTrue(work.constraints.requiresBatteryNotLow())
        assertNull("nothing waits", once)

        val person = app.below.session.now.value.person!!.id
        app.run { app.below.session.remove(person) }
        app.until("nobody is left to look for") { regular == null }
    }

    @Test
    fun aFinishedRecordGoesAlsoWhenTheAppIsEndedAtOnce() {
        open()
        finishOffline(join())
        app.until("it is asked for") { once != null }
        assertEquals(TimeUnit.MINUTES.toMillis(10), once!!.initialDelayMillis)
        assertAsksFor(once!!, NET_CAPABILITY_INTERNET)
        assertFalse(once!!.constraints.requiresBatteryNotLow())
    }

    @Test
    fun whatWaitsWhenTheAppIsLeftGoesAsSoonAsThereIsAConnection() {
        open()
        val engine = join()
        app.background.appLeft()
        app.later()
        assertNull("nothing waits yet", once)
        finishOffline(engine)
        app.until("it is asked for") { once != null }
        val before = once!!.id
        app.background.appLeft()
        app.until("it goes earlier") { once?.id != before }
        assertEquals(0L, once!!.initialDelayMillis)

        app.below.direct()
        assertEquals(0, received)
        WorkManagerTestInitHelper.getTestDriver(app)!!.setAllConstraintsMet(once!!.id)
        app.until("it is there") { once == null && received == 1 }
    }

    @Test
    fun whatAPersonHasToSendThemselvesIsNoReasonToWakeThePhone() {
        open()
        val byHand = """{"settings":{"auto_send":false,"keep_sent_days":30,"allow_edit_sent":false}}"""
        val engine = join()
        finishOffline(engine, byHand)
        app.until("it is there") { engine.state.value.progress.values.singleOrNull()?.byHand == true }
        app.background.appLeft()
        app.later()
        assertNull(once)
    }

    @Test
    fun triesAgainLaterAndLater() {
        finishOffline(join())
        assertEquals(Result.retry(), work())
        assertEquals("comes again anyway", Result.success(), work(regular = true))
        assertEquals(0, received)
        app.below.direct()
        // The record waits longer after each try as well, whoever asks for the next.
        app.below.phone.sleep(TimeUnit.HOURS.toMillis(1))
        assertEquals(Result.success(), work())
        assertEquals(1, received)
    }

    @Test
    fun largeFilesThatNeedWifiWakeThePhoneOnceItIsThere() {
        val engine = join()
        app.below.server.addForm("form-1")
        app.below.phone.network.facts.value = NetworkFacts(offline = false, metered = true, id = "mobile")
        app.run {
            engine.sendNow()
            engine.vault.setWifiOnly(true)
            app.below.line = noNetwork
            val record = engine.vault.newDraft("form-1", "form-1-v1")
            engine.vault.addFile(record, "film.mp4", ByteArray(1_100_000))
            engine.finalise(record)
        }
        assertEquals("the answers wait, too", Result.retry(), work())
        assertNull(onWifi)
        app.below.direct()
        assertEquals("nothing is left that could go now", Result.success(), work())
        val asked = onWifi!!
        assertAsksFor(asked, NET_CAPABILITY_INTERNET, NET_CAPABILITY_NOT_METERED)
        assertEquals("comes again on Wi-Fi only", Result.retry(), work(onWifi = true))
        assertEquals(Result.success(), work(regular = true))
        assertEquals("is asked for once", asked.id, onWifi!!.id)
        assertEquals(0, received)

        app.below.phone.network.facts.value = NetworkFacts(offline = false, metered = false, id = "wifi")
        WorkManagerTestInitHelper.getTestDriver(app)!!.setAllConstraintsMet(asked.id)
        app.until("it is there") { received == 1 && onWifi == null }
    }

    @Test
    fun sendsWithoutAnybodyAndWithoutAPin() {
        val engine = join()
        finishOffline(engine)
        app.run { app.below.session.lock() }
        app.below.direct()
        assertEquals(Result.success(), work())
        assertEquals(1, received)
        assertFalse(engine.vault.unlocked.value)
    }

    @Test
    fun aFaultIsTriedAgainAndEndsNothing() {
        app.fault = IllegalStateException("made up")
        assertEquals(Result.retry(), work())
        app.fault = null
        assertEquals(Result.success(), work())
    }

    @Test
    fun saysNothingAboutAnybody() {
        for (isUrgent in listOf(true, false)) {
            val request = app.background.oneTime(isUrgent)
            assertTrue(request.workSpec.input.keyValueMap.isEmpty())
            assertEquals(setOf(SendingWorker::class.java.name), request.tags)
            assertEquals(isUrgent, request.workSpec.expedited)
            assertEquals(BackoffPolicy.EXPONENTIAL, request.workSpec.backoffPolicy)
        }
        assertEquals(setOf(SendingWorker.IS_ON_WIFI), app.background.wifi().workSpec.input.keyValueMap.keys)
        assertEquals(setOf(SendingWorker.IS_REGULAR), app.background.periodic().workSpec.input.keyValueMap.keys)
    }
}
