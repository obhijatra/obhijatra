// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
package io.github.obhijatra.app.capture.photo

import android.Manifest.permission.CAMERA
import android.app.Activity
import android.app.Application
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.test.assertIsDisplayed
import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.junit4.v2.createAndroidComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.test.core.app.ApplicationProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import io.github.obhijatra.app.capture.CapturedFile
import io.github.obhijatra.app.capture.Samples
import io.github.obhijatra.app.capture.assertEasyToPress
import io.github.obhijatra.app.capture.permission.PermissionGate
import io.github.obhijatra.app.capture.permission.PermissionReason
import io.github.obhijatra.app.capture.show
import io.github.obhijatra.app.capture.words
import io.github.obhijatra.app.core.strings.R
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config

@RunWith(AndroidJUnit4::class)
@Config(sdk = [36])
class PhotoCameraTest {
    @get:Rule
    val compose = createAndroidComposeRule<ComponentActivity>()

    private val photos = mutableListOf<CapturedFile>()
    private var shots = 0

    private val app = ApplicationProvider.getApplicationContext<Application>()

    @Before
    fun allowed() = shadowOf(app).grantPermissions(CAMERA)

    private interface NothingElse : Application.ActivityLifecycleCallbacks {
        override fun onActivityStarted(activity: Activity) = Unit

        override fun onActivityResumed(activity: Activity) = Unit

        override fun onActivityPaused(activity: Activity) = Unit

        override fun onActivityStopped(activity: Activity) = Unit

        override fun onActivitySaveInstanceState(activity: Activity, outState: Bundle) = Unit

        override fun onActivityDestroyed(activity: Activity) = Unit
    }

    @Composable
    private fun Taking(ready: Boolean = true) = PermissionGate(PermissionReason.TakePhoto) {
        TakingPhoto(
            maxPixels = null,
            ready = ready,
            shoot = { RawPhoto(Samples.packed(90 + ++shots, 60), 0) },
            onPhoto = photos::add
        ) { Text("The camera") }
    }

    private fun show(ready: Boolean = true) = compose.show { Taking(ready) }

    private fun take() {
        compose.words(R.string.fill_photo_take).performClick()
        val picture = words(R.string.fill_photo_given)
        compose.waitUntil(5000) {
            compose.onAllNodes(hasContentDescription(picture)).fetchSemanticsNodes().isNotEmpty()
        }
    }

    private fun widths() = photos.map { Samples.decoded(it).width }

    @Test
    fun thePersonLooksAtThePhotoBeforeItIsUsed() {
        show()
        compose.assertEasyToPress()
        take()
        compose.onNodeWithContentDescription(words(R.string.fill_photo_given)).assertIsDisplayed()
        compose.onNodeWithText("The camera").assertDoesNotExist()
        compose.assertEasyToPress()
        assertTrue(photos.isEmpty())

        compose.words(R.string.fill_photo_again).performClick()
        compose.onNodeWithText("The camera").assertIsDisplayed()
        take()
        compose.words(R.string.android_capture_photo_use).performClick()
        compose.waitForIdle()
        assertEquals(listOf(92), widths())
    }

    @Test
    fun goingBackFromThePhotoLeadsToTheCamera() {
        show()
        take()
        compose.runOnUiThread { compose.activity.onBackPressedDispatcher.onBackPressed() }
        compose.onNodeWithText("The camera").assertIsDisplayed()
        assertTrue(!compose.activity.isFinishing && photos.isEmpty())
    }

    @Test
    fun withoutACameraNothingCanBePressed() {
        show(ready = false)
        compose.words(R.string.fill_photo_take).assertIsNotEnabled()
    }

    @Test
    fun aPhotoSurvivesTurningThePhone() {
        val scenario = compose.activityRule.scenario
        val screen: @Composable () -> Unit = { Taking() }
        scenario.onActivity { it.setContent(content = screen) }
        take()
        // As a real activity does, the new one shows the same screen from its first moment.
        app.registerActivityLifecycleCallbacks(object : NothingElse {
            override fun onActivityCreated(activity: Activity, savedInstanceState: Bundle?) =
                (activity as ComponentActivity).setContent(content = screen)
        })
        scenario.recreate()
        compose.words(R.string.android_capture_photo_use).performClick()
        compose.waitForIdle()
        assertEquals(listOf(91), widths())
    }
}
