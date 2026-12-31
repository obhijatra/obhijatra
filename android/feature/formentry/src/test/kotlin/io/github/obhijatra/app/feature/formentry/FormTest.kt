// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.formentry

import android.graphics.Bitmap
import android.os.Looper
import androidx.compose.foundation.gestures.scrollBy
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.semantics.getOrNull
import androidx.compose.ui.test.AndroidComposeUiTest
import androidx.compose.ui.test.ComposeUiTest
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.SemanticsNodeInteraction
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.hasAnyAncestor
import androidx.compose.ui.test.hasClickAction
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.hasScrollAction
import androidx.compose.ui.test.hasScrollToNodeAction
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.isRoot
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onFirst
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performScrollToNode
import androidx.compose.ui.test.performTextReplacement
import androidx.compose.ui.test.v2.runComposeUiTest
import androidx.core.graphics.createBitmap
import io.github.obhijatra.app.core.designsystem.testing.Look
import io.github.obhijatra.app.core.designsystem.testing.assertFitForEveryone
import io.github.obhijatra.app.core.designsystem.testing.showIn
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.words
import io.github.obhijatra.app.engine.api.SessionOptions
import java.io.ByteArrayOutputStream
import java.time.Duration
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.async
import kotlinx.coroutines.cancel
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows.shadowOf
import org.robolectric.annotation.Config

/** Lets the main thread, which is this one, take up what the engine has done elsewhere. */
internal fun until(condition: () -> Boolean) {
    val end = System.nanoTime() + 20_000_000_000
    while (!condition()) {
        shadowOf(Looper.getMainLooper()).idle()
        check(System.nanoTime() < end) { "This takes too long." }
        Thread.sleep(1)
    }
    shadowOf(Looper.getMainLooper()).idle()
}

/** What tests of forms share: opening one without a phone, and waiting for the engine. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [36])
internal abstract class FormTest {
    protected val host = TestHost(mapOf("well.png" to picture()))
    protected val scope = CoroutineScope(SupervisorJob() + Dispatchers.Main.immediate)

    @After
    fun end() = scope.cancel()

    protected fun open(
        form: TestForm,
        options: SessionOptions = SessionOptions(),
        correction: Correction? = null
    ): FillState = wait { FillState.open(form.load(host::formFile), host, scope, options, correction) }

    protected fun <T> wait(work: suspend () -> T): T {
        val done = scope.async { work() }
        until { done.isCompleted }
        @Suppress("OPT_IN_USAGE")
        return done.getCompleted()
    }

    /** The form on a screen, as a person sees it. */
    protected fun show(state: FillState, phone: Phone = Phone(), walk: Walk.() -> Unit) = runComposeUiTest {
        setContent { Filler(state, phone) }
        Walk(this, state).apply { settle() }.walk()
    }

    /** Takes a picture of a screen of the form, and checks that everyone can use it. */
    protected fun shoot(
        name: String,
        look: Look,
        form: TestForm,
        options: SessionOptions = SessionOptions(),
        correction: Correction? = null,
        phone: Phone = Phone(),
        walk: Walk.() -> Unit
    ) {
        val language = if (look.language.startsWith("bn")) "bn" else "en"
        val state = open(form, options.copy(language = language), correction)
        showIn(
            look,
            name,
            before = {
                val person = Walk(this, state).apply { settle() }
                person.walk()
                person.lookAtTheRest()
            }
        ) { Filler(state, phone) }
        state.close()
    }

    companion object {
        /** A picture that came with the form: a blue square with a white edge. */
        fun picture(width: Int = 320, height: Int = 200): ByteArray {
            val bitmap = Bitmap.createBitmap(width, height, Bitmap.Config.ARGB_8888)
            for (x in 0 until width) {
                for (y in 0 until height) {
                    val isEdge = minOf(x, y, width - 1 - x, height - 1 - y) < 12
                    bitmap.setPixel(x, y, if (isEdge) 0xFFFFFFFF.toInt() else 0xFF14647D.toInt())
                }
            }
            return ByteArrayOutputStream().also { bitmap.compress(Bitmap.CompressFormat.PNG, 100, it) }.toByteArray()
        }
    }
}

@Composable
internal fun Filler(state: FillState, phone: Phone) = CompositionLocalProvider(LocalPhone provides phone) {
    FormFiller(state, looks = { Text("Aa") }, help = { Text("Call the office.") })
}

/** A person with the form in the hand. */
internal class Walk(val ui: ComposeUiTest, val state: FillState) {
    fun word(id: Int, vararg values: Pair<String, Any>): String = RuntimeEnvironment.getApplication().words(id, *values)

    /** Until the engine has answered and nothing moves any more. */
    fun settle() {
        until { !state.isBusy }
        ui.waitForIdle()
    }

    fun press(text: String) {
        reach(hasText(text) and hasClickAction()).performClick()
        settle()
    }

    /** A box that opens a list. */
    fun openList(label: String) {
        reach(hasContentDescription(label, substring = true) and hasClickAction()).performClick()
        settle()
    }

    /** Scrolls the page there if it is not on the screen yet, as a finger would. */
    private fun reach(what: SemanticsMatcher): SemanticsNodeInteraction {
        scrollTo(what)
        val isInList = ui.onAllNodes(what and hasAnyAncestor(hasScrollAction())).fetchSemanticsNodes().isNotEmpty()
        return ui.onNode(what).apply { if (isInList) performScrollTo() }
    }

    private fun scrollTo(what: SemanticsMatcher) {
        val lists = ui.onAllNodes(hasScrollToNodeAction())
        if (ui.onAllNodes(what).fetchSemanticsNodes().isEmpty() && lists.fetchSemanticsNodes().isNotEmpty()) {
            lists.onFirst().performScrollToNode(what)
        }
    }

    /** The checker sees only what is on the screen, so the page is moved on under it and back again. */
    fun lookAtTheRest() {
        val list = state.view.list
        val isCovered = state.cover != null || ui.onAllNodes(isRoot()).fetchSemanticsNodes().size > 1
        if (isCovered || !list.canScrollForward) return
        val (row, offset) = list.firstVisibleItemIndex to list.firstVisibleItemScrollOffset
        while (list.canScrollForward) {
            scroll { list.scrollBy(list.layoutInfo.viewportSize.height * 0.6f) }
            ui.assertFitForEveryone()
        }
        scroll { list.scrollToItem(row, offset) }
    }

    private fun scroll(by: suspend () -> Unit) {
        val scrolling = CoroutineScope(Dispatchers.Main.immediate).async { by() }
        await { scrolling.isCompleted }
    }

    /** Lets time go by, for what waits before it does something. */
    fun later(milliseconds: Long) {
        shadowOf(Looper.getMainLooper()).idleFor(Duration.ofMillis(milliseconds))
        ui.mainClock.advanceTimeBy(milliseconds)
        settle()
    }

    fun press(id: Int, vararg values: Pair<String, Any>) = press(word(id, *values))

    /** A button that is only a sign. */
    fun sign(id: Int, vararg values: Pair<String, Any>) {
        reach(hasContentDescription(word(id, *values))).performClick()
        settle()
    }

    /** The words of the form in the language it is shown in. */
    fun say(english: String, bangla: String) = if (state.view.screen.language.startsWith("E")) english else bangla

    @OptIn(ExperimentalTestApi::class)
    fun back() {
        val activity = (ui as AndroidComposeUiTest<*>).activity!!
        ui.runOnUiThread { activity.onBackPressedDispatcher.onBackPressed() }
        settle()
    }

    fun next() = press(R.string.common_next)

    fun previous() = press(R.string.common_previous)

    fun menu() = sign(R.string.common_more_options)

    fun type(text: String, field: Int = 0) {
        ui.onAllNodes(hasSetTextAction())[field].performTextReplacement(text)
        settle()
    }

    fun goTo(field: String) {
        val node = runBlocking { state.session.find(field) }!!.id
        state.goTo(node, At.Question(node))
        settle()
        awaitPictures()
    }

    /** They are read by another thread, and what stands below moves down when they come. */
    private fun awaitPictures() {
        val names = state.view.page?.questions.orEmpty().mapNotNull { it.media.image }
        await { names.all { state.gallery.pictures.known(Pictures.keyOf(it, PictureSide.PAGE)) != null } }
    }

    /** Scrolls until it is there. */
    fun sees(text: String) {
        val said = hasText(text, substring = true)
        // The contents come from the engine, which works elsewhere.
        val loading = word(R.string.common_loading).let { hasText(it) or hasContentDescription(it) }

        fun isLoading() = ui.onAllNodes(loading).fetchSemanticsNodes().isNotEmpty()
        if (isLoading()) await { !isLoading() }
        scrollTo(said)
        ui.onAllNodes(said).onFirst().assertExists()
    }

    fun sees(id: Int, vararg values: Pair<String, Any>) = sees(word(id, *values))

    /** A field says what is wrong with it. */
    fun complains(text: String) = ui.onNode(
        SemanticsMatcher("error with '$text'") { text in it.config.getOrNull(SemanticsProperties.Error).orEmpty() }
    ).assertExists()

    /** For work that the screen itself has given to another thread. */
    fun await(condition: () -> Boolean) {
        until {
            ui.waitForIdle()
            condition()
        }
        settle()
    }

    /** Types into the search of a long list, until only so many choices are left. */
    fun search(text: String, left: Int) {
        type(text)
        later(1_000)
        val question = state.view.page!!.questions.single()
        await {
            // On a busy computer the search for what stood there before may only now end. The wait for the last letter
            // begins after it, and on this clock it ends only when somebody moves it on.
            ui.mainClock.advanceTimeBy(100)
            state.searches.listed(question).size == left
        }
    }

    fun misses(text: String) = ui.onAllNodesWithText(text, substring = true).assertCountEquals(0)

    fun misses(id: Int, vararg values: Pair<String, Any>) = misses(word(id, *values))
}
