// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import android.content.Context
import androidx.compose.material3.SnackbarHostState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveableStateHolder
import androidx.compose.ui.test.ComposeUiTest
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.hasAnyAncestor
import androidx.compose.ui.test.hasClickAction
import androidx.compose.ui.test.hasContentDescription
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.isDialog
import androidx.compose.ui.test.onFirst
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextReplacement
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.sync.device.session.MadeUpApp
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.async
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.TestCoroutineScheduler
import org.junit.rules.TemporaryFolder

/** Goes where the screens send the person, as the app does: one place upon the other. */
internal class WalkingHost(app: MadeUpApp, from: WorkPlace) : TestHost(app) {
    val at = mutableStateListOf(from)
    val snackbars = SnackbarHostState()
    val latest = MutableStateFlow<String?>(null)
    private val kept = sortedMapOf<Int, WorkHolder?>()

    /** Whoever comes back to a place finds it as it was. */
    fun keep(depth: Int, make: () -> WorkHolder?): WorkHolder? = kept.getOrPut(depth, make)

    override fun go(place: WorkPlace, instead: Boolean) {
        super.go(place, instead)
        // The four main screens stand side by side.
        if (place is WorkPlace.Main) {
            at.clear()
        } else if (instead) {
            at.removeAt(at.lastIndex)
        }
        at += place
        kept.tailMap(at.size).clear()
    }

    override fun back() {
        super.back()
        kept.remove(at.size)
        at.removeAt(at.lastIndex)
    }

    override fun say(text: Context.() -> String) {
        super.say(text)
        latest.value = said.last()
    }
}

/** The place that is open; nothing once the store is locked, or when it is a place of another module. */
@Composable
private fun OpenPlace(work: AtWork, host: WalkingHost) {
    val now by work.app.session.now.collectAsState()
    val said by host.latest.collectAsState()
    LaunchedEffect(said) { said?.let { host.snackbars.showSnackbar(it) } }
    if (now.working !== work.engine) return
    val place = host.at.last()
    rememberSaveableStateHolder().SaveableStateProvider("${host.at.size} $place") {
        key(host.at.size, place) {
            val holder = remember { host.keep(host.at.size) { work.hold(place) } }
            CompositionLocalProvider(LocalClock provides { work.app.phone.now() }) {
                holder?.let { WorkScreen(it, host.snackbars) }
            }
        }
    }
}

/** Somebody who goes through the app: every press gives the app and the screen the time they need. */
@OptIn(ExperimentalTestApi::class, ExperimentalCoroutinesApi::class)
internal class Walk(val screen: ComposeUiTest, val work: AtWork, private val clock: TestCoroutineScheduler) {
    private val host = work.host as WalkingHost
    val at: List<WorkPlace> get() = host.at.toList()

    /** Lets half a minute pass on the phone, in small steps, so that whatever is going on comes to its end. */
    fun rest() = repeat(30) {
        clock.advanceTimeBy(1_000)
        clock.runCurrent()
        screen.waitForIdle()
    }

    /** Presses a button, or a sign that says this only to those who cannot see. */
    fun press(words: String) {
        val sign = hasContentDescription(words) and hasClickAction()
        val signs = screen.onAllNodes(sign)
        if (signs.fetchSemanticsNodes().isEmpty()) screen.press(words) else signs.onFirst().performClick()
        rest()
    }

    /** Presses the button with these [words] in the dialog that asks whether it is meant. */
    fun confirm(words: String) {
        screen.onNode(hasText(words) and hasClickAction() and hasAnyAncestor(isDialog())).performClick()
        rest()
    }

    fun write(field: Int, text: String) {
        screen.onAllNodes(hasSetTextAction())[field].performTextReplacement(text)
        screen.waitForIdle()
        // A search begins once the person pauses.
        screen.mainClock.advanceTimeBy(500)
        rest()
    }

    fun back() = press(said(R.string.common_back))

    fun goTo(place: WorkPlace) {
        host.go(place)
        rest()
    }

    fun sees(words: String) {
        val what = hasText(words, substring = true)
        screen.scrollTo(what)
        screen.onAllNodes(what).onFirst().assertExists()
    }

    fun seesNo(words: String) = check(screen.onAllNodes(hasText(words)).fetchSemanticsNodes().isEmpty()) { words }

    /** Something that happens elsewhere, or that only the store knows. */
    fun soon(what: suspend AtWork.() -> Unit) = clock.finish { work.what() }.also { rest() }
}

/** Lets time pass until [work] is done. */
@OptIn(ExperimentalCoroutinesApi::class)
private fun <T> TestCoroutineScheduler.finish(work: suspend () -> T): T {
    val scope = CoroutineScope(StandardTestDispatcher(this))
    val done = scope.async { work() }
    while (!done.isCompleted) {
        advanceTimeBy(100)
        runCurrent()
    }
    return done.getCompleted()
}

/** Somebody joins once the [office] has done its part, does something [before], and then stands at the place [from]. */
@OptIn(ExperimentalTestApi::class)
internal fun walk(
    folder: TemporaryFolder,
    from: WorkPlace,
    office: MadeUpApp.() -> Unit,
    before: suspend AtWork.() -> Unit,
    act: Walk.() -> Unit
) {
    val clock = TestCoroutineScheduler()
    val app = MadeUpApp(folder.root, clock)
    try {
        val host = WalkingHost(app, from)
        val work = clock.finish { app.work(office, host).also { it.before() } }
        onScreen({ OpenPlace(work, host) }) { Walk(this, work, clock).run { rest().also { act() } } }
    } finally {
        app.scope.cancel()
    }
}
