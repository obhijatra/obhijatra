// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem.testing

import android.os.SystemClock
import android.view.InputDevice
import android.view.InputEvent
import android.view.KeyCharacterMap
import android.view.KeyEvent
import android.view.View
import android.view.WindowManager.LayoutParams
import android.view.inspector.WindowInspector
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.semantics.SemanticsNode
import androidx.compose.ui.semantics.SemanticsProperties
import androidx.compose.ui.semantics.getOrNull
import androidx.compose.ui.test.SemanticsMatcher
import androidx.compose.ui.test.SemanticsNodeInteractionsProvider
import androidx.compose.ui.test.hasClickAction
import androidx.compose.ui.test.hasSetTextAction
import androidx.compose.ui.test.isEnabled
import androidx.compose.ui.test.isFocused
import androidx.test.platform.app.InstrumentationRegistry
import org.robolectric.util.ReflectionHelpers
import org.robolectric.util.ReflectionHelpers.ClassParameter

/**
 * A keyboard that is attached to the phone. Its keys take the way that Android itself gives them, into the window in
 * front: the first one ends the time of touching, and only then can anything but a field have the focus. For the main
 * thread, with Robolectric.
 *
 * @param rest lets the app do what follows from a key, to its end.
 */
class Keyboard(private val ui: SemanticsNodeInteractionsProvider, private val rest: () -> Unit) {
    /** Presses keys one after the other, codes of [KeyEvent], while [held] is held down: [KeyEvent.META_SHIFT_ON]. */
    fun press(vararg keys: Int, held: Int = 0) = keys.forEach { key ->
        val now = SystemClock.uptimeMillis()
        for (action in listOf(KeyEvent.ACTION_DOWN, KeyEvent.ACTION_UP)) send(event(now, action, key, held = held))
        rest()
    }

    /** Holds a key down for so many repetitions, and lets it go. */
    fun hold(key: Int, repetitions: Int) {
        val now = SystemClock.uptimeMillis()
        for (n in 0..repetitions) send(event(now, KeyEvent.ACTION_DOWN, key, n))
        send(event(now, KeyEvent.ACTION_UP, key))
        rest()
    }

    /** Presses the keys that write this. */
    fun type(text: String) {
        val events = KeyCharacterMap.load(KeyCharacterMap.VIRTUAL_KEYBOARD).getEvents(text.toCharArray())
        checkNotNull(events) { "This keyboard cannot write \"$text\"." }.forEach(::send)
        rest()
    }

    private fun event(start: Long, action: Int, key: Int, repeat: Int = 0, held: Int = 0) =
        KeyEvent(start, SystemClock.uptimeMillis(), action, key, repeat, held, 0, 0, 0, InputDevice.SOURCE_KEYBOARD)

    private fun send(event: KeyEvent) {
        val window = front()
        callOnRoot(
            window,
            "enqueueInputEvent",
            ClassParameter.from(InputEvent::class.java, event),
            ClassParameter.from(Class.forName("android.view.InputEventReceiver"), null),
            ClassParameter.from(Int::class.java, 0),
            ClassParameter.from(Boolean::class.java, true)
        )
        if (window.isInTouchMode) return
        // On a phone all windows, also those to come, learn from one that nobody touches any more.
        InstrumentationRegistry.getInstrumentation().setInTouchMode(false)
        for (other in WindowInspector.getGlobalWindowViews().filter(View::isInTouchMode)) {
            callOnRoot(other, "touchModeChanged", ClassParameter.from(Boolean::class.java, false))
        }
    }

    /** The window that gets the keys. Android gives it the focus when it comes; Robolectric leaves it where it was. */
    private fun front(): View {
        val windows = WindowInspector.getGlobalWindowViews()
        val front = windows.last { (it.layoutParams as LayoutParams).flags and LayoutParams.FLAG_NOT_FOCUSABLE == 0 }
        if (front.hasWindowFocus()) return front
        for (window in windows.filter(View::hasWindowFocus) + front) {
            callOnRoot(window, "windowFocusChanged", ClassParameter.from(Boolean::class.java, window === front))
        }
        rest()
        return front
    }

    private fun callOnRoot(window: View, name: String, vararg values: ClassParameter<*>) {
        val root = ReflectionHelpers.callInstanceMethod<Any>(window, "getViewRootImpl")
        ReflectionHelpers.callInstanceMethod<Any?>(root, name, *values)
    }

    /** What has the focus, by all its words; null when nothing has. */
    val focused: String? get() = focus()?.said()

    /** The focus as a node of the window in front. */
    fun focus(): SemanticsNode? = ui.onAllNodes(isFocused()).fetchSemanticsNodes().lastOrNull()

    /**
     * Presses TAB until the focus is on something with these [words]. Fails when it comes round without, or when the
     * screen does not move to what has the focus.
     */
    fun goTo(words: String, by: Int = KeyEvent.KEYCODE_TAB) {
        val stops = mutableListOf<String?>()
        repeat(MOST_STOPS) {
            val now = focus()
            if (now?.said()?.contains(words) == true) {
                return check(!now.boundsInRoot.isEmpty) { "\"$words\" has the focus, but is not on the screen." }
            }
            press(by)
            stops += focused
        }
        throw AssertionError("The keyboard never comes to \"$words\". It came to: ${stops.distinct()}")
    }

    /** Goes to something with these [words] and presses Enter there. */
    fun choose(words: String) {
        goTo(words)
        press(KeyEvent.KEYCODE_ENTER)
    }

    /**
     * Goes round the screen once with TAB, and gives what it has never come to although it can be pressed, written in
     * or moved.
     */
    fun missed(): List<String> {
        val met = mutableListOf<Int>()
        val seen = HashMap<Int, String>()
        while (true) {
            for (thing in ui.onAllNodes(CAN_BE_USED).fetchSemanticsNodes()) seen[thing.id] = thing.said()
            press(KeyEvent.KEYCODE_TAB)
            // After the last thing the focus may leave the window for a moment, and begins again with the first.
            val now = focus() ?: run {
                press(KeyEvent.KEYCODE_TAB)
                focus()
            }
            checkNotNull(now) { "Nothing has the focus." }
            check(!now.boundsInRoot.isEmpty) { "\"${now.said()}\" has the focus, but is not on the screen." }
            if (now.id in met) return (seen - met).values.toList()
            met += now.id
        }
    }

    private companion object {
        const val MOST_STOPS = 80
        val CAN_BE_USED = isEnabled() and
            (hasClickAction() or hasSetTextAction() or SemanticsMatcher.keyIsDefined(SemanticsActions.SetProgress))
    }
}

/** What a node says of itself, as one line. */
private fun SemanticsNode.said(): String = listOfNotNull(
    config.getOrNull(SemanticsProperties.ContentDescription)?.joinToString(" "),
    config.getOrNull(SemanticsProperties.Text)?.joinToString(" ") { it.text },
    config.getOrNull(SemanticsProperties.HintText),
    config.getOrNull(SemanticsProperties.EditableText)?.text,
    config.getOrNull(SemanticsProperties.StateDescription)
).filter(String::isNotEmpty).joinToString(", ")
