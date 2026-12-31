// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.fill

import android.content.Context
import android.content.res.Configuration
import android.os.Looper
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.test.ComposeUiTest
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.v2.runComposeUiTest
import io.github.obhijatra.app.capture.CapturedFile
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsTheme
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.engine.api.FormEngine
import io.github.obhijatra.app.feature.formentry.LocalPhone
import io.github.obhijatra.app.feature.formentry.Phone
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.SyncEngine
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import io.github.obhijatra.app.sync.device.session.MadeUpApp
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.OpenRecord
import io.github.obhijatra.app.sync.device.vault.RecordSummary
import io.github.obhijatra.app.sync.device.vault.Vault
import java.time.Duration
import java.util.Locale
import java.util.UUID
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.async
import kotlinx.coroutines.cancel
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.TestCoroutineScheduler
import kotlinx.coroutines.withContext
import org.junit.After
import org.junit.Before
import org.junit.Rule
import org.junit.rules.TemporaryFolder
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config

/**
 * A person with a phone: the real screens, the real form engine and the real store, with a made-up server behind them.
 * The store and the server live by the made-up clock of [scheduler], the screens by Android's own made-up one; the
 * form engine works on threads of its own, so [until] lets a little time go by on all of them until something is so.
 */
@OptIn(ExperimentalCoroutinesApi::class)
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36])
internal abstract class FillTest {
    @get:Rule
    val folder = TemporaryFolder()

    private val scheduler = TestCoroutineScheduler()
    private val account = UUID.randomUUID().toString()
    protected lateinit var app: MadeUpApp
    protected lateinit var engine: SyncEngine
    protected val vault: Vault get() = engine.vault
    protected val forms = FormEngine.find()

    /** What the made-up camera takes next. */
    var photo: CapturedFile = Photo(0)
    private var fate: Fate? = null

    /** The app is dead: nobody waits for what it was about to show. */
    val isDead get() = fate?.let { it.isDeath && it.hasStruck } == true

    @Before
    fun begin() {
        fate = null
        photo = Photo(0)
        app = MadeUpApp(folder.newFolder(), scheduler)
    }

    @After
    fun end() = app.scope.cancel()

    /** Somebody has joined, and these forms are on the phone. */
    protected fun join(vararg publish: () -> Unit) {
        publish.forEach { it() }
        join()
    }

    /** The same person joins, for the first time or once more. */
    protected fun join() {
        engine = wait { app.join("Rahima Khatun", account) }
        sync()
    }

    protected fun publish(id: String = "form-1", change: String = "{}", xform: String = Forms.well(id)): () -> Unit =
        { app.server.addForm(id, change, xform) }

    protected fun sync() = wait { engine.sendNow() }

    /** One record of the form is with the server. Gives its instance. */
    protected fun sendOne(name: String = "Three Palms"): String {
        val place = Shown(Task.New("form-1"), "before").arrive()
        place.onScreen {
            fillIn(name)
            finish()
        }
        place.close()
        sync()
        return app.server.packages.stored.last()
    }

    /** The office asks for a correction. */
    protected fun review(instance: String, note: String) {
        app.server.review(instance, "has_issues", """{"note":"$note","may_edit":true}""")
        sync()
    }

    /** @param step how much of the made-up time goes by between two looks, in milliseconds. */
    fun until(what: String = "This", step: Long = 2, isSo: () -> Boolean) {
        val end = System.nanoTime() + 20_000_000_000
        while (!isSo()) {
            check(System.nanoTime() < end) { "$what does not come." }
            turn(step)
            Thread.sleep(1)
        }
        turn(step)
    }

    private fun turn(step: Long) {
        scheduler.advanceTimeBy(step)
        scheduler.runCurrent()
        shadowOf(Looper.getMainLooper()).idleFor(Duration.ofMillis(step))
    }

    /** Lets so much time go by, for what waits before it does something. */
    protected fun later(milliseconds: Long) = repeat(20) { turn(milliseconds / 20) }

    protected fun <T> wait(work: suspend () -> T): T {
        val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)
        val done = scope.async { work() }
        until(step = 50) { done.isCompleted }
        return done.getCompleted()
    }

    /** This happens to the store when the [step]-th thing from now on is written. */
    protected fun strike(step: Int, code: PhoneFault.Code) {
        fate = Fate(step, code).also { app.phone.databases.fault = it }
    }

    protected val hasStruck get() = fate?.hasStruck == true

    /** This begins when the [step]-th thing from now on is written. */
    protected fun meanwhile(step: Int, work: suspend () -> Unit) {
        val begin = { CoroutineScope(Dispatchers.Main).launch { work() }.let {} }
        fate = Fate(step, null, begin).also { app.phone.databases.fault = it }
    }

    /** The app dies just before the [step]-th thing from now on is stored. */
    protected fun dieAt(step: Int) = strike(step, PhoneFault.Code.STORAGE_UNAVAILABLE)

    /** The store works again. */
    protected fun relieve() {
        fate = null
        app.phone.databases.fault = {}
    }

    /** The app is ended and opened again. The person enters the PIN. */
    protected fun startAgain() {
        fate = null
        wait { app.openAgain() }
        unlock()
    }

    protected fun unlock() {
        wait { app.session.unlock(GOOD_PIN) }
        engine = checkNotNull(app.session.now.value.working)
    }

    // ---- What is stored ----

    protected fun records(vararg states: RecordSummary.State): List<OpenRecord> = wait {
        vault.records.list(*states).map { vault.records.open(it.id) }
    }

    protected fun drafts() = records(RecordSummary.State.DRAFT)

    protected fun finished() =
        records(RecordSummary.State.WAITING, RecordSummary.State.SENT, RecordSummary.State.ATTENTION)

    /** Not read on the main thread: the store may be busy with work that goes on only when that thread is free. */
    protected fun filesOf(record: OpenRecord): Map<String, ByteArray> = wait {
        vault.files.list(record.summary.id).mapNotNull { file ->
            try {
                val content = vault.files.content(file.id)
                file.name to withContext(Dispatchers.IO) { content.stream().use { it.readBytes() } }
            } catch (e: DeviceError) {
                // At this very moment the form may throw away a photo in whose place another one has come.
                if (vault.files.get(file.id) != null) throw e
                null
            }
        }.toMap()
    }

    /** A draft with this in its answers is stored, and that the person was at the question with this field. */
    protected fun isKept(answer: String, at: String) = drafts().any {
        answer in it.answers.xml && Place.of(it.answers.place).at.orEmpty().substringAfterLast('/') == at
    }

    // ---- The screen ----

    /** One place in the app: it keeps its [mark], as the app would, while its holder may come and go. */
    protected inner class Shown(private val task: Task, private val mark: String = "place-1") : FormsHost {
        val led = mutableListOf<String>()
        var language = "en"
        private var scope = newScope()
        var holder = newHolder()
            private set

        val stage: FillStage get() = holder.stage.value
        val open: FillStage.Open get() = stage as FillStage.Open

        private fun newScope() = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)

        private fun newHolder() = FillHolder(engine, scope, this, task, mark, forms)

        /** The app leaves the place, or is locked. */
        fun close() = scope.cancel()

        /** The place is shown again, after a lock or because the app was started again. */
        fun again() = apply {
            close()
            scope = newScope()
            holder = newHolder()
        }

        fun arrive() = apply { until("The form") { stage !is FillStage.Opening } }

        override suspend fun device() = "phone-1"

        override fun words(): Context = inLanguage(language)

        override fun back() {
            led += "back"
        }

        override fun toForms() {
            led += "forms"
        }

        override fun compareKeys(form: String) {
            led += "keys of $form"
        }

        override fun newVersion() {
            led += "new version"
        }

        override fun answersOnScreen(shown: Boolean) {
            led += if (shown) "answers" else "no answers"
        }

        override fun whenShortOfMemory(forget: () -> Unit) = AutoCloseable {}

        fun onScreen(walk: Hand.() -> Unit) = runComposeUiTest {
            setContent {
                DsTheme { CompositionLocalProvider(LocalPhone provides camera()) { FillScreen(holder) } }
            }
            Hand(this, this@FillTest).walk()
        }
    }

    private fun inLanguage(tag: String): Context {
        val context = RuntimeEnvironment.getApplication()
        val configuration = Configuration(context.resources.configuration)
        configuration.setLocale(Locale.forLanguageTag(tag))
        return context.createConfigurationContext(configuration)
    }

    private fun camera() = Phone(camera = { _, _, onPhoto -> DsButton("Click", { onPhoto(photo) }) })
}
