// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.enrol

import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import io.github.obhijatra.app.core.strings.Language
import io.github.obhijatra.app.sync.device.Now
import io.github.obhijatra.app.sync.device.Session
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import io.github.obhijatra.app.sync.device.session.MadeUpApp
import java.io.File
import java.nio.file.Files
import kotlin.time.Duration.Companion.minutes
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.collect
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.TestCoroutineScheduler
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.runTest

/**
 * Stands for the app around the screens of this module, on a made-up phone with a made-up server: it remembers which
 * screen is shown, fills it, and goes where it is told. What [whereTo] says is all that it knows itself.
 */
@OptIn(ExperimentalCoroutinesApi::class)
internal class Shell(folder: File, private val scheduler: TestCoroutineScheduler) : EnrolHost {
    init {
        // Java finds the database's driver by itself only for the class loader that asks first. Robolectric has one of
        // its own, and in one run there are tests with it and without it.
        Class.forName("org.sqlite.JDBC")
    }

    /** Everything of the app that lies below its screens. */
    val below = MadeUpApp(folder, scheduler)

    /** What the person did not ask for but got: "work", "language BANGLA", "said …". */
    val told = mutableListOf<String>()
    var languageChosen = false

    lateinit var joining: Joining
        private set

    /** The screen in front, and null for somebody's work. */
    var screen: EnrolDestination? = null
        private set

    /** What fills it. */
    var holder by mutableStateOf<Any?>(null)
        private set

    /** Whose work is open. */
    var person: String? = null
        private set
    private var opening = true

    /** What was shown to the person who was working when the app was locked. */
    private var behind: EnrolDestination? = null

    private lateinit var main: CoroutineScope
    lateinit var place: CoroutineScope
        private set
    lateinit var enrol: Enrol
        private set

    val server get() = below.server
    val time = scheduler.timeSource
    val session: Session get() = below.session
    val now: Now get() = session.now.value

    /** The app opens. */
    suspend fun open() {
        opening = true
        joining = Joining()
        main = scope()
        place = scope()
        enrol = Enrol(session, joining, below.scope, below.phone.network.facts, this, time)
        session.start()
        lead()
        opening = false
        main.launch { session.now.collect { lead() } }
        quiet()
    }

    private fun scope() = CoroutineScope(StandardTestDispatcher(scheduler) + SupervisorJob())

    fun close() {
        main.cancel()
        place.cancel()
    }

    /** The app is closed, and opened once more on the same files. */
    suspend fun openAgain() {
        close()
        below.openAgain()
        screen = null
        holder = null
        behind = null
        person = null
        open()
    }

    fun lead() {
        when (val way = whereTo(now, Here(screen, person, opening), languageChosen, joining.offered)) {
            Way.Stay -> Unit

            is Way.Show -> show(way.screen)

            Way.GoOn -> show(behind)

            Way.Begin -> {
                person = now.person?.id
                told += "work"
                show(null)
            }
        }
    }

    private fun show(to: EnrolDestination?) {
        if (to == screen && holder != null) return
        if (to == EnrolDestination.Unlock) behind = screen?.takeIf { it.needsPin }
        place.cancel()
        place = scope()
        screen = to
        holder = to?.let { enrol.fill(it, place) }
        // The wait after wrong PINs is counted only while somebody looks at it.
        (holder as? UnlockHolder)?.let { lock -> place.launch { lock.state.collect() } }
    }

    override fun go(to: EnrolDestination) = show(to)

    override fun leave() {
        show(null)
        lead()
    }

    override fun joined(first: EnrolDestination) {
        person = now.person?.id
        behind = null
        show(first)
    }

    override fun choose(language: Language) {
        languageChosen = true
        told += "language $language"
    }

    override fun say(words: Int) {
        told += "said $words"
    }

    /** Somebody opens a link, or shares a message with one, in another app. */
    fun opensLink(text: String) {
        joining.offer(text)
        lead()
        quiet()
    }

    // ---- What tests do ----

    /** Lets everything happen that can happen now. */
    fun quiet() = scheduler.runCurrent()

    /** Lets this much time pass. */
    suspend fun pass(ms: Long) {
        delay(ms)
        quiet()
    }

    /** From now on nothing new fits on the phone, or it does again. */
    fun diskIsFull(full: Boolean) {
        below.phone.databases.fault = { sql ->
            if (full && sql.startsWith("INSERT")) throw PhoneFault(PhoneFault.Code.STORAGE_FULL)
        }
    }

    /** What fills the screen that is shown now. */
    inline fun <reified H> at(): H {
        quiet()
        return checkNotNull(holder as? H) { "${H::class.simpleName} is not there but $screen" }
    }

    fun enter(pin: String, digit: (Int) -> Unit) = pin.forEach { digit(it.digitToInt()) }

    /** Enters a new PIN twice, and lets the store be made. */
    fun choosesPin(pin: String = NEW_PIN) {
        val choosing = at<ChoosePinHolder>()
        choosing.begin()
        repeat(2) {
            enter(pin, choosing::digit)
            choosing.enter()
        }
        quiet()
    }

    /** Joins with a link that was scanned, and stays at the first forms until the server has told everything. */
    suspend fun joins(link: String = below.link(), pin: String = NEW_PIN) {
        go(EnrolDestination.Scan)
        at<ScanHolder>().read(link)
        at<JoinCheckHolder>().join()
        choosesPin(pin)
        pass(10_000)
    }

    fun unlocks(pin: String = NEW_PIN) {
        val lock = at<UnlockHolder>()
        enter(pin, lock::digit)
        lock.unlock()
        quiet()
    }

    companion object {
        const val NEW_PIN = "482915"
        const val OTHER_PIN = "735208"
    }
}

/** Runs a test with an app that has just been opened on a new phone. */
internal fun onANewPhone(prepare: Shell.() -> Unit = {}, test: suspend Shell.() -> Unit) =
    runTest(timeout = 2.minutes) { shell(this, prepare, test) }

private suspend fun shell(scope: TestScope, prepare: Shell.() -> Unit, test: suspend Shell.() -> Unit) {
    val folder = Files.createTempDirectory("phone").toFile()
    val shell = Shell(folder, scope.testScheduler)
    try {
        shell.prepare()
        shell.open()
        shell.test()
        shell.close()
    } finally {
        shell.below.scope.cancel()
        folder.deleteRecursively()
    }
}
