// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import android.Manifest.permission.ACCESS_LOCAL_NETWORK
import android.content.pm.PackageManager.PERMISSION_DENIED
import android.content.pm.PackageManager.PERMISSION_GRANTED
import android.provider.Settings
import androidx.activity.ComponentActivity
import androidx.activity.compose.LocalActivity
import androidx.compose.runtime.Composable
import androidx.compose.ui.test.ComposeUiTest
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.hasAnyAncestor
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.isDialog
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.errorWords
import io.github.obhijatra.app.sync.device.DeviceError.Code
import io.github.obhijatra.app.sync.device.SyncState
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config

/** Android keeps the app from a server in the same network until the person allows it. */
@OptIn(ExperimentalTestApi::class)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36])
class ClosedNetworkTest {
    private val app = shadowOf(RuntimeEnvironment.getApplication())
    private var opened = 0
    private val actions = FrameActions(networkOpened = { opened++ })
    private lateinit var activity: ComponentActivity
    private val closed = frame(WAITING.copy(connection = Connection.OFFLINE, barrier = "local_network_closed"))

    private val heading = said(R.string.android_capture_network_ask)
    private val why = said(R.string.android_capture_network_why)

    private fun screen(content: @Composable () -> Unit, act: ComposeUiTest.() -> Unit) = onScreen({
        activity = LocalActivity.current as ComponentActivity
        content()
    }, act)

    /** A finished record waits. */
    private val page = Loaded.Here(outbox(listOf(record("r1", Stage.WAITING, "Asim’s household"))))

    private fun onOutbox(frame: Frame = closed, act: ComposeUiTest.() -> Unit) =
        screen({ OutboxScreen(page, frame, actions) }, act)

    /** The person presses "Continue", and then says yes or no to Android. */
    @Suppress("DEPRECATION")
    private fun ComposeUiTest.answer(yes: Boolean, mayAskAgain: Boolean = true) {
        runOnIdle {
            shadowOf(activity.packageManager).setShouldShowRequestPermissionRationale(ACCESS_LOCAL_NETWORK, mayAskAgain)
        }
        press(said(R.string.common_continue))
        runOnIdle {
            val asked = shadowOf(activity).lastRequestedPermission
            assertEquals(listOf(ACCESS_LOCAL_NETWORK), asked.requestedPermissions.asList())
            if (yes) app.grantPermissions(ACCESS_LOCAL_NETWORK)
            val answer = intArrayOf(if (yes) PERMISSION_GRANTED else PERMISSION_DENIED)
            activity.onRequestPermissionsResult(asked.requestCode, asked.requestedPermissions, answer)
        }
        waitForIdle()
    }

    @Test
    fun `where sending is shown the person reads why, and allows it`() {
        val screens = listOf<@Composable () -> Unit>(
            { OutboxScreen(page, closed, actions) },
            { FormsScreen(home(page = page()), closed, actions) }
        )
        for ((i, content) in screens.withIndex()) {
            app.denyPermissions(ACCESS_LOCAL_NETWORK)
            screen(content) {
                scrollTo(hasText(why))
                assertEquals("Nobody is asked before they have read why", i, opened)
                answer(yes = true)
                assertEquals(i + 1, opened)
                onNodeWithText(heading).assertDoesNotExist()
            }
        }
    }

    @Test
    fun `after a refusal it can be asked again, and at last there is the way to the settings`() = onOutbox {
        answer(yes = false)
        onNodeWithText(why).assertExists()
        answer(yes = false, mayAskAgain = false)
        onNodeWithText(said(R.string.android_capture_network_blocked)).assertExists()
        press(said(R.string.android_capture_open_settings))
        assertEquals(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, app.nextStartedActivity.action)
        assertEquals(0, opened)
    }

    @Test
    fun `the page about sending asks too, whatever came of the last try`() =
        onOutbox(closed.copy(sendNow = SendNow(finished = true, error = "local_network_closed"))) {
            onNodeWithText(speaker().standing(closed.sending).text).performClick()
            waitForIdle()
            onAllNodes(hasText(why) and hasAnyAncestor(isDialog())).assertCountEquals(1)
        }

    @Test
    fun `whoever has another reason to wait is not asked`() = onOutbox(frame(WAITING)) {
        onNodeWithText(heading).assertDoesNotExist()
    }

    @Test
    fun `sending that is kept back says so, and speaks of no bad line`() {
        val sync = SyncState(unsent = 2, error = Code.LOCAL_NETWORK_CLOSED, nextTry = NOW)
        val shown = sync.shown()
        assertTrue(shown.networkClosed)
        assertEquals(Connection.OFFLINE, shown.connection)
        assertEquals(speaker().errorWords("local_network_closed"), speaker().whyWaiting(shown))
        assertNull(sync.copy(error = Code.NO_CONNECTION).shown().barrier)
    }

    @Test
    fun `whoever has a certificate that is not accepted reads so, and is asked for nothing`() =
        readsWhyNothingGoes(Code.CERTIFICATE_REFUSED, "certificate_refused")

    @Test
    fun `whoever is at an address of the office where nobody vouches for the server reads so`() =
        readsWhyNothingGoes(Code.CERTIFICATE_UNKNOWN, "certificate_unknown")

    private fun readsWhyNothingGoes(code: Code, named: String) {
        val shown = SyncState(unsent = 2, error = code, nextTry = NOW).shown()
        val words = speaker().errorWords(named)
        assertEquals(words, speaker().whyWaiting(shown))
        onOutbox(frame(shown)) {
            onNodeWithText(words, substring = true).assertExists()
            onNodeWithText(heading).assertDoesNotExist()
        }
    }

    private fun speaker() = RuntimeEnvironment.getApplication()
}
