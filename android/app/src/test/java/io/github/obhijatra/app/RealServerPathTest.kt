// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

import android.util.Log
import androidx.compose.ui.test.junit4.v2.createEmptyComposeRule
import androidx.test.core.app.ActivityScenario
import androidx.test.core.app.ApplicationProvider
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.work.Configuration
import androidx.work.testing.SynchronousExecutor
import androidx.work.testing.WorkManagerTestInitHelper
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.network.OkHttpHttp
import io.github.obhijatra.app.feature.formentry.Phone as Senses
import io.github.obhijatra.app.fill.Photo
import io.github.obhijatra.app.sync.device.AboutDevice
import io.github.obhijatra.app.sync.device.Device
import io.github.obhijatra.app.sync.device.DeviceOptions
import io.github.obhijatra.app.sync.device.LastPerson
import io.github.obhijatra.app.sync.device.Session
import io.github.obhijatra.app.sync.device.office.Office
import io.github.obhijatra.app.sync.device.office.RealServer
import io.github.obhijatra.app.sync.device.office.ServerProgram
import io.github.obhijatra.app.sync.device.office.withItsOwnCertificate
import io.github.obhijatra.app.sync.device.phone.JdbcDatabases
import io.github.obhijatra.app.sync.device.phone.Phone
import io.github.obhijatra.app.sync.device.phone.TestKeys
import io.github.obhijatra.app.sync.device.phone.TestNetwork
import io.github.obhijatra.app.sync.device.vault.cheapCost
import java.io.File
import java.nio.file.Files
import java.util.concurrent.TimeUnit
import kotlin.time.Duration.Companion.seconds
import kotlin.time.TimeSource
import kotlinx.coroutines.Dispatchers
import org.junit.Assume.assumeTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import org.junit.runner.RunWith
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode
import org.robolectric.shadows.ShadowLooper

/** The app with a phone that has the time and the connection of this computer; its key store is a made-up one. */
internal class ObhijatraOnThisComputer : ObhijatraApp() {
    private val files: File = Files.createTempDirectory("phone").toFile()
    private val phone = object : Phone {
        override val databases = JdbcDatabases(files, Dispatchers.IO.limitedParallelism(1))
        override val keys = TestKeys()
        override val network = TestNetwork()
        override val http = OkHttpHttp(plainHttpHosts = setOf("localhost"))

        override fun now() = System.currentTimeMillis()

        override fun elapsed() = System.nanoTime() / 1_000_000

        override fun random() = Math.random()

        override fun freeSpace() = 10L shl 30
    }

    override fun onCreate() {
        val quiet = Configuration.Builder().setMinimumLoggingLevel(Log.ASSERT).setExecutor(SynchronousExecutor())
        WorkManagerTestInitHelper.initializeTestWorkManager(this, quiet.build())
        super.onCreate()
    }

    override fun makeGraph(): AppGraph {
        val about = AboutDevice("Android 16", "This computer")
        val device = Device(phone, scope, DeviceOptions(BuildConfig.VERSION_NAME, about, { "bn" }, pinCost = cheapCost))
        val nobody = object : LastPerson {
            override var id: String? = null
        }
        val senses = Senses(camera = { _, _, onPhoto -> DsButton("Click", { onPhoto(Photo(0)) }) })
        return AppGraph(phone, Session(device, scope, nobody), scope, senses)
    }

    override fun onTerminate() {
        super.onTerminate()
        files.deleteRecursively()
    }
}

/**
 * The path that FirstPathTest goes on an emulator, here on the made-up phone: whether the app and the real server
 * understand each other shows without an emulator too. Needs the server program, which OBHIJATRA_BIN names.
 */
@RunWith(AndroidJUnit4::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [36], application = ObhijatraOnThisComputer::class, qualifiers = "w360dp-h800dp-xhdpi")
internal class RealServerPathTest {
    @get:Rule
    val folder = TemporaryFolder()

    @get:Rule
    val compose = createEmptyComposeRule()

    private val hand = object : Fingers(compose, ApplicationProvider.getApplicationContext()) {
        override fun waitUntil(what: String, isSo: () -> Boolean) {
            val start = TimeSource.Monotonic.markNow()
            while (!isSo()) {
                check(start.elapsedNow() < 60.seconds) { "waited too long" }
                // The time of the main thread is not that of this computer.
                ShadowLooper.idleMainLooper(10, TimeUnit.MILLISECONDS)
                compose.waitForIdle()
                Thread.sleep(2)
            }
        }

        override fun goBack() = error("nothing here goes back this way")
    }

    private fun program(): String {
        val program = System.getProperty("OBHIJATRA_BIN")
        assumeTrue("OBHIJATRA_BIN does not name the server program", program != null)
        return checkNotNull(program)
    }

    /** The server is in the network of the phone and has made its certificate itself. Nobody has installed anything. */
    @Test
    fun `the first path in an office without internet`() {
        val port = ServerProgram.freePort()
        val address = "https://127.0.0.1:$port"
        ServerProgram(program(), folder.root, port, "--office", "127.0.0.1", "--office-page", "off").use { server ->
            val code = server.said("code=([A-Z0-9]{5}-[A-Z0-9]{5})")
            val office = Office.setUp(address, code, withItsOwnCertificate(OkHttpHttp(), address))
            ActivityScenario.launch(MainActivity::class.java).use { window ->
                val path = FirstPath(hand, Prepared(office), { press("Click") }) {}
                path.joins(afterChoosing = window::recreate)
                path.sendsARecord()
            }
        }
    }

    @Test
    fun `the first path against the real server`() {
        RealServer(program(), folder.root).use { server ->
            ActivityScenario.launch(MainActivity::class.java).use { window ->
                val path = FirstPath(hand, Prepared(server.office), { press("Click") }) {}
                path.joins(afterChoosing = window::recreate)
                path.sendsARecord()
                path.corrects()
                path.comesBack()
                path.sendsAPhoto()
            }
        }
    }
}
