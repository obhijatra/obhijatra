// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.permission

import android.Manifest.permission.ACCESS_COARSE_LOCATION
import android.Manifest.permission.ACCESS_FINE_LOCATION
import android.Manifest.permission.ACCESS_LOCAL_NETWORK
import android.Manifest.permission.CAMERA
import android.app.Application
import android.provider.Settings
import androidx.activity.ComponentActivity
import androidx.activity.compose.LocalActivityResultRegistryOwner
import androidx.activity.result.ActivityResultRegistry
import androidx.activity.result.ActivityResultRegistryOwner
import androidx.activity.result.contract.ActivityResultContract
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.Text
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.junit4.v2.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.core.app.ActivityOptionsCompat
import androidx.lifecycle.Lifecycle
import androidx.test.core.app.ApplicationProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import io.github.obhijatra.app.capture.assertEasyToPress
import io.github.obhijatra.app.capture.show
import io.github.obhijatra.app.capture.words
import io.github.obhijatra.app.core.strings.R
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config

@RunWith(AndroidJUnit4::class)
@Config(sdk = [36])
class PermissionGateTest {
    @get:Rule
    val compose = createAndroidComposeRule<ComponentActivity>()

    private val app = shadowOf(ApplicationProvider.getApplicationContext<Application>())
    private val packages = shadowOf(ApplicationProvider.getApplicationContext<Application>().packageManager)

    /** Stands for Android's question: notes what it was asked and does what the person would. */
    private class Question : ActivityResultRegistry() {
        val asked = mutableListOf<List<String>>()
        var person: () -> Unit = {}

        override fun <I, O> onLaunch(
            requestCode: Int,
            contract: ActivityResultContract<I, O>,
            input: I,
            options: ActivityOptionsCompat?
        ) {
            asked += (input as Array<*>).map { it as String }
            person()
            dispatchResult(requestCode, emptyMap<String, Boolean>())
        }
    }

    private val question = Question()

    private fun gate(reason: PermissionReason) {
        val owner = object : ActivityResultRegistryOwner {
            override val activityResultRegistry = question
        }
        compose.show {
            CompositionLocalProvider(LocalActivityResultRegistryOwner provides owner) {
                PermissionGate(reason, otherWay = { Text("Type it instead") }) { Text("The camera") }
            }
        }
    }

    private fun agree() = compose.words(R.string.common_continue).performClick()

    private fun refuse(mayAskAgain: Boolean, vararg names: String) {
        question.person = { names.forEach { packages.setShouldShowRequestPermissionRationale(it, mayAskAgain) } }
    }

    @Test
    fun androidIsAskedOnlyAfterThePersonHasReadWhy() {
        gate(PermissionReason.ScanCode)
        compose.words(R.string.android_capture_scan_why).assertIsDisplayed()
        compose.onNodeWithText("Type it instead").assertIsDisplayed()
        compose.assertEasyToPress()
        assertTrue(question.asked.isEmpty())

        question.person = { app.grantPermissions(CAMERA) }
        agree()

        assertEquals(listOf(listOf(CAMERA)), question.asked)
        compose.onNodeWithText("The camera").assertIsDisplayed()
        compose.onNodeWithText("Type it instead").assertIsDisplayed()
    }

    @Test
    fun theNetworkOfTheServerIsAskedForLikeTheRest() {
        gate(PermissionReason.ReachServer)
        compose.words(R.string.android_capture_network_why).assertIsDisplayed()
        repeat(2) {
            refuse(mayAskAgain = it == 0, ACCESS_LOCAL_NETWORK)
            agree()
        }
        compose.words(R.string.android_capture_network_blocked).assertIsDisplayed()
        assertEquals(List(2) { listOf(ACCESS_LOCAL_NETWORK) }, question.asked)
        app.grantPermissions(ACCESS_LOCAL_NETWORK)
        compose.activityRule.scenario.moveToState(Lifecycle.State.STARTED)
        compose.activityRule.scenario.moveToState(Lifecycle.State.RESUMED)
        compose.onNodeWithText("The camera").assertIsDisplayed()
    }

    @Test
    fun whoeverHasAllowedItIsNotAsked() {
        app.grantPermissions(CAMERA)
        gate(PermissionReason.TakePhoto)
        compose.onNodeWithText("The camera").assertIsDisplayed()
        assertTrue(question.asked.isEmpty())
    }

    @Test
    fun afterARefusalThePersonMayStillChangeTheirMind() {
        gate(PermissionReason.ScanCode)
        refuse(mayAskAgain = true, CAMERA)
        agree()
        compose.words(R.string.android_capture_camera_refused).assertIsDisplayed()
        compose.onNodeWithText("The camera").assertDoesNotExist()
        compose.onNodeWithText("Type it instead").assertIsDisplayed()

        question.person = { app.grantPermissions(CAMERA) }
        agree()
        compose.onNodeWithText("The camera").assertIsDisplayed()
    }

    @Test
    fun aFinalRefusalLeadsToTheSettings() {
        gate(PermissionReason.ScanCode)
        refuse(mayAskAgain = true, CAMERA)
        agree()
        refuse(mayAskAgain = false, CAMERA)
        agree()

        compose.words(R.string.android_capture_camera_blocked).assertIsDisplayed()
        compose.words(R.string.common_continue).assertDoesNotExist()
        compose.words(R.string.android_capture_open_settings).performClick()
        val opened = app.nextStartedActivity
        assertEquals(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, opened.action)
        assertEquals("package:${compose.activity.packageName}", opened.dataString)
        assertEquals(2, question.asked.size)

        compose.activityRule.scenario.moveToState(Lifecycle.State.STARTED)
        app.grantPermissions(CAMERA)
        compose.activityRule.scenario.moveToState(Lifecycle.State.RESUMED)
        compose.onNodeWithText("The camera").assertIsDisplayed()
        assertNull(app.nextStartedActivity)
    }

    @Test
    fun aQuestionBrushedAsideIsNoFinalRefusal() {
        gate(PermissionReason.ScanCode)
        refuse(mayAskAgain = false, CAMERA)
        agree()
        compose.words(R.string.android_capture_camera_refused).assertIsDisplayed()
        // Nothing but silence a second time means that Android does not ask any more.
        agree()
        compose.words(R.string.android_capture_camera_blocked).assertIsDisplayed()
    }

    @Test
    fun anApproximatePlaceIsNotEnough() {
        gate(PermissionReason.RecordPlace)
        compose.words(R.string.android_capture_place_precise).assertIsDisplayed()
        question.person = {
            app.grantPermissions(ACCESS_COARSE_LOCATION)
            packages.setShouldShowRequestPermissionRationale(ACCESS_FINE_LOCATION, true)
        }
        agree()
        compose.words(R.string.android_capture_place_approximate).assertIsDisplayed()

        refuse(mayAskAgain = false, ACCESS_FINE_LOCATION)
        agree()
        compose.words(R.string.android_capture_place_blocked).assertIsDisplayed()
        assertEquals(List(2) { listOf(ACCESS_FINE_LOCATION, ACCESS_COARSE_LOCATION) }, question.asked)
    }

    @Test
    fun itAlsoStandsInAPageThatScrolls() {
        app.grantPermissions(ACCESS_COARSE_LOCATION)
        compose.show {
            Column(Modifier.verticalScroll(rememberScrollState())) {
                PermissionGate(PermissionReason.RecordPlace) { Text("The place") }
            }
        }
        compose.words(R.string.common_continue).performScrollTo().assertIsDisplayed()
    }
}
