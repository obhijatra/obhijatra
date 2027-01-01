// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import android.Manifest
import android.graphics.Bitmap
import android.graphics.Canvas
import android.os.Build
import android.os.StrictMode
import android.os.strictmode.Violation
import android.util.Log
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.junit4.v2.createEmptyComposeRule
import androidx.core.graphics.createBitmap
import androidx.test.core.app.ActivityScenario
import androidx.test.core.app.ApplicationProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import androidx.test.uiautomator.UiDevice
import io.github.obhijatra.app.core.network.OkHttpHttp
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.sync.device.office.Office
import io.github.obhijatra.app.sync.device.office.withItsOwnCertificate
import java.io.File
import java.util.Locale
import java.util.concurrent.CopyOnWriteArrayList
import kotlin.time.Duration.Companion.seconds
import org.junit.Assert.assertEquals
import org.junit.Assume.assumeTrue
import org.junit.Before
import org.junit.FixMethodOrder
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.junit.runners.MethodSorters

/**
 * The first complete path of a person on a phone, against the real server: with Android's own key store, database,
 * keyboard and camera. android/tools/first_path.sh starts the server, installs an app that nobody has used yet, and
 * says as arguments where the server is and with which code it is set up. RealServerPathTest goes the same path
 * without an emulator.
 *
 * The script goes the path twice: to a server on the phone's own "localhost", and to one in the network around the
 * phone that has made its certificate itself, as in an office without internet. Nobody installs that certificate.
 *
 * The tests go on from each other, in the order of their names: a phone is joined only once.
 */
@RunWith(AndroidJUnit4::class)
@FixMethodOrder(MethodSorters.NAME_ASCENDING)
class FirstPathTest {
    @get:Rule
    val compose = createEmptyComposeRule()
    private val instrumentation = InstrumentationRegistry.getInstrumentation()
    private val phone = UiDevice.getInstance(instrumentation)

    private val hand = object : Fingers(compose, ApplicationProvider.getApplicationContext()) {
        @OptIn(ExperimentalTestApi::class)
        override fun waitUntil(what: String, isSo: () -> Boolean) =
            compose.waitUntil(what, LIMIT.inWholeMilliseconds, isSo)

        override fun goBack() {
            phone.pressBack()
        }
    }

    /** Also what happens while a test waits for something else. The app itself only writes it into the log. */
    @Before
    fun watch() = instrumentation.runOnMainSync {
        val everything = StrictMode.ThreadPolicy.Builder().detectDiskReads().detectDiskWrites().detectNetwork()
        StrictMode.setThreadPolicy(everything.penaltyListener(Runnable::run, waits::add).build())
    }

    @Test
    fun firstRecordGoesFromTheCodeToTheOfficeAndBack() = onThePhone { path ->
        path.joins()
        hasJoined = true
        path.sendsARecord()
        path.corrects()
    }

    /**
     * Looks at what all the tests before have seen, so its name must be the last one. A phone with a slow disk would
     * stand still at every one of these.
     */
    @Test
    fun theMainThreadWaitedForNothing() {
        assumeTrue("Nobody has worked before.", hasJoined)
        // In the app as people get it the places in the code have no names any more. The test build tells them.
        assumeTrue("This build cannot say where it waited.", BuildConfig.DEBUG)
        val ours = waits.map { it.stackTrace.toList() }.filter { stack ->
            // Opening a file of settings only looks whether its folder is there; the file is read elsewhere.
            val classes = stack.map { it.className }
            classes.any { it.startsWith(PACKAGE) } && classes.none { it.startsWith(FirstPathTest::class.java.name) } &&
                stack.none { it.methodName == "getSharedPreferences" }
        }
        assertEquals("", ours.distinct().joinToString("\n\n") { it.take(SHOWN_FRAMES).joinToString("\n") })
    }

    @Test
    fun photoFromTheCameraOfThePhoneArrives() {
        assumeTrue("Nobody has joined.", hasJoined)
        val app = instrumentation.targetContext.packageName
        instrumentation.uiAutomation.grantRuntimePermission(app, Manifest.permission.CAMERA)
        onThePhone { path ->
            path.comesBack()
            path.sendsAPhoto()
        }
    }

    private fun onThePhone(way: (FirstPath) -> Unit) = ActivityScenario.launch(MainActivity::class.java).use { window ->
        try {
            way(FirstPath(hand, prepared, { takePhoto() }) { keepPicture(window, it) })
        } catch (e: Throwable) {
            keepPicture(window, "failed")
            throw e
        }
    }

    private fun takePhoto() = hand.run {
        // The button of the question has the same words as the one of the camera.
        misses(R.string.fill_photo_choose)
        press(R.string.fill_photo_take)
        press(R.string.android_capture_photo_use)
    }

    // ---- Pictures ----

    /** Goes to android/app/build/outputs/connected_android_test_additional_output. Sheets are not in it. */
    private fun keepPicture(window: ActivityScenario<MainActivity>, name: String) {
        val folder = InstrumentationRegistry.getArguments().getString("additionalTestOutputDir") ?: return
        try {
            lateinit var picture: Bitmap
            // Drawn by the app itself: on Android 17 a picture of the screen stops at the emulator's simple graphics.
            window.onActivity {
                val screen = it.window.decorView
                picture = createBitmap(screen.width, screen.height)
                screen.draw(Canvas(picture))
            }
            File(folder, "first-path-%02d-$name.png".format(Locale.ROOT, ++pictures)).outputStream().use {
                picture.compress(Bitmap.CompressFormat.PNG, 100, it)
            }
        } catch (e: Exception) {
            // The test is about something else.
            Log.w("FirstPathTest", "no picture of \"$name\"", e)
        }
    }

    private companion object {
        /** An emulator without a real graphics chip is far slower than a phone. */
        val LIMIT = 90.seconds
        const val PACKAGE = "io.github.obhijatra.app."
        const val SHOWN_FRAMES = 40

        val waits = CopyOnWriteArrayList<Violation>()
        var hasJoined = false
        var pictures = 0

        /** Once: the code for setting up a server is of no use a second time. */
        val prepared by lazy {
            val server = argument("server")
            val office = if (server.startsWith("https://")) {
                allowTheNetworkAround()
                Office.setUp(server, argument("code"), withItsOwnCertificate(OkHttpHttp(), server))
            } else {
                Office.setUp(server, argument("code"))
            }
            Prepared(office)
        }

        /** Android 17 asks the person before the app may reach a server nearby; ClosedNetworkTest is about that. */
        fun allowTheNetworkAround() {
            if (Build.VERSION.SDK_INT < Build.VERSION_CODES.CINNAMON_BUN) return
            val app = InstrumentationRegistry.getInstrumentation()
            app.uiAutomation.grantRuntimePermission(
                app.targetContext.packageName,
                Manifest.permission.ACCESS_LOCAL_NETWORK
            )
        }

        fun argument(name: String) = checkNotNull(InstrumentationRegistry.getArguments().getString(name)) {
            "Without the argument \"$name\" this test cannot run; see android/tools/first_path.sh."
        }
    }
}
