// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.fill

import android.content.Context
import android.content.res.Configuration
import android.graphics.Bitmap
import android.os.Looper
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.graphics.asAndroidBitmap
import androidx.compose.ui.test.ComposeUiTest
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.captureToImage
import androidx.compose.ui.test.hasClickAction
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.hasScrollToNodeAction
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.isEnabled
import androidx.compose.ui.test.isRoot
import androidx.compose.ui.test.onFirst
import androidx.compose.ui.test.onLast
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollToNode
import androidx.compose.ui.test.performTextReplacement
import androidx.compose.ui.test.v2.runComposeUiTest
import io.github.obhijatra.app.capture.CapturedFile
import io.github.obhijatra.app.core.designsystem.DsButton
import io.github.obhijatra.app.core.designsystem.DsTheme
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.engine.api.FormEngine
import io.github.obhijatra.app.feature.formentry.LocalPhone
import io.github.obhijatra.app.feature.formentry.Phone
import io.github.obhijatra.app.sync.device.SyncEngine
import io.github.obhijatra.app.sync.device.session.MadeUpApp
import io.github.obhijatra.app.sync.device.vault.GOOD_PIN
import io.github.obhijatra.app.sync.device.vault.OpenRecord
import io.github.obhijatra.app.sync.device.vault.RecordSummary
import io.github.obhijatra.app.sync.device.vault.Vault
import java.io.ByteArrayOutputStream
import java.io.File
import java.time.Duration
import java.util.Locale
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.async
import kotlinx.coroutines.cancel
import kotlinx.coroutines.test.TestCoroutineScheduler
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
    protected lateinit var app: MadeUpApp
    protected lateinit var engine: SyncEngine
    protected val vault: Vault get() = engine.vault
    protected val forms = FormEngine.find()

    /** The app is dead: nobody waits for what it was about to show. */
    protected var isDead = false

    @Before
    fun begin() {
        app = MadeUpApp(folder.newFolder(), scheduler)
    }

    @After
    fun end() = app.scope.cancel()

    /** Somebody has joined, and these forms are on the phone. */
    protected fun join(vararg publish: () -> Unit) {
        publish.forEach { it() }
        engine = wait { app.join("Rahima Khatun") }
        wait { engine.sendNow() }
    }

    protected fun sync() = wait { engine.sendNow() }

    /** @param step how much of the made-up time goes by between two looks, in milliseconds. */
    protected fun until(what: String = "This", step: Long = 2, isSo: () -> Boolean) {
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

    /** The app is ended and opened again. The person enters the PIN. */
    protected fun startAgain() {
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

    protected fun filesOf(record: OpenRecord): Map<String, ByteArray> = wait {
        vault.files.list(record.summary.id).associate { file ->
            file.name to vault.files.content(file.id).stream().use { it.readBytes() }
        }
    }

    // ---- The screen ----

    /** One place in the app: it keeps its [mark], as the app would, while its holder may come and go. */
    protected inner class Shown(private val task: Task, private val mark: String = "place-1") : FormsHost {
        val led = mutableListOf<String>()
        var language = "en"
        override val device = "phone-1"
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

        fun onScreen(walk: Hand.() -> Unit) = runComposeUiTest {
            setContent {
                DsTheme { CompositionLocalProvider(LocalPhone provides camera()) { FillScreen(holder) } }
            }
            Hand(this).walk()
        }
    }

    private fun inLanguage(tag: String): Context {
        val context = RuntimeEnvironment.getApplication()
        val configuration = Configuration(context.resources.configuration)
        configuration.setLocale(Locale.forLanguageTag(tag))
        return context.createConfigurationContext(configuration)
    }

    private fun camera() = Phone(camera = { _, _, onPhoto -> DsButton("Click", { onPhoto(Photo) }) })

    /** What a person does with it. Each step waits for what it needs; after the app has died nothing happens. */
    protected inner class Hand(val ui: ComposeUiTest) {
        fun word(id: Int, vararg values: Pair<String, Any>): String =
            RuntimeEnvironment.getApplication().words(id, *values)

        private fun has(what: SemanticsMatcher) = ui.onAllNodes(what).fetchSemanticsNodes().isNotEmpty()

        private fun find(what: SemanticsMatcher, name: String) = until(name) {
            ui.waitForIdle()
            if (!isDead && !has(what)) scrollTo(what)
            isDead || has(what)
        }

        private fun scrollTo(what: SemanticsMatcher) {
            val lists = ui.onAllNodes(hasScrollToNodeAction())
            if (lists.fetchSemanticsNodes().isEmpty()) return
            try {
                lists.onFirst().performScrollToNode(what)
            } catch (_: AssertionError) {
                // Not on this page, or not yet.
            }
        }

        fun sees(text: String) = find(hasText(text, substring = true), text)

        fun sees(id: Int, vararg values: Pair<String, Any>) = sees(word(id, *values))

        fun misses(text: String) {
            ui.waitForIdle()
            check(!has(hasText(text, substring = true))) { "$text is there." }
        }

        fun misses(id: Int) = misses(word(id))

        fun press(text: String) = press(hasText(text), text)

        fun press(id: Int, vararg values: Pair<String, Any>) = press(word(id, *values))

        /** A button that is only a sign. */
        fun sign(id: Int) = press(hasContentDescription(word(id)), word(id))

        private fun press(what: SemanticsMatcher, name: String) {
            val button = what and hasClickAction() and isEnabled()
            find(button, name)
            if (!isDead) ui.onAllNodes(button).onLast().performClick()
            ui.waitForIdle()
        }

        /** Types the answer to this question and goes on. */
        fun answer(question: String, text: String) {
            type(question, text)
            next()
        }

        fun type(question: String, text: String) {
            sees(question)
            find(hasSetTextAction(), "A field")
            if (!isDead) ui.onAllNodes(hasSetTextAction()).onFirst().performTextReplacement(text)
            ui.waitForIdle()
        }

        fun choose(question: String, choice: String) {
            sees(question)
            press(choice)
            next()
        }

        fun next() = press(R.string.common_next)

        /** A picture for the person who writes the tests. */
        fun shoot(name: String) {
            ui.waitForIdle()
            val to = File("build/outputs/pictures").apply { mkdirs() }
            File(to, "$name.png").outputStream().use {
                ui.onAllNodes(isRoot()).onLast().captureToImage().asAndroidBitmap()
                    .compress(Bitmap.CompressFormat.PNG, 100, it)
            }
        }
    }

    /** What the made-up camera takes. */
    protected object Photo : CapturedFile {
        val bytes: ByteArray by lazy {
            val picture = Bitmap.createBitmap(64, 48, Bitmap.Config.ARGB_8888)
            for (x in 0 until 64) {
                for (y in 0 until 48) {
                    picture.setPixel(
                        x,
                        y,
                        (x * 4 shl 16) or (y * 5) or (0xFF shl 24)
                    )
                }
            }
            ByteArrayOutputStream().also { picture.compress(Bitmap.CompressFormat.PNG, 100, it) }.toByteArray()
        }
        override val name = null
        override val type = "image/png"
        override val size = null

        override fun open() = bytes.inputStream()
    }
}
