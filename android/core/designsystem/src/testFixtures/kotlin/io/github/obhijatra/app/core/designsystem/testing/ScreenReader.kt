// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem.testing

import android.accessibilityservice.AccessibilityServiceInfo
import android.os.Looper
import android.view.View
import android.view.ViewGroup
import android.view.accessibility.AccessibilityEvent
import android.view.accessibility.AccessibilityManager
import android.view.accessibility.AccessibilityNodeInfo
import android.view.accessibility.AccessibilityNodeProvider
import android.view.accessibility.AccessibilityRecord
import android.view.inspector.WindowInspector
import androidx.compose.ui.test.MainTestClock
import androidx.core.view.accessibility.AccessibilityNodeInfoCompat
import java.time.Duration
import org.robolectric.RuntimeEnvironment
import org.robolectric.Shadows.shadowOf
import org.robolectric.util.ReflectionHelpers
import org.robolectric.util.ReflectionHelpers.ClassParameter

/**
 * Somebody who hears the app and does not see it. Only what Android is given for a screen reader counts here: an
 * element without a size, or outside the screen, is not. From when this is made on, the app takes a screen reader to be
 * switched on. For the main thread, with Robolectric.
 *
 * @param rest lets the app do what follows from a press, to its end.
 */
class ScreenReader(private val clock: MainTestClock, private val rest: () -> Unit) {
    private val manager =
        shadowOf(RuntimeEnvironment.getApplication().getSystemService(AccessibilityManager::class.java))

    init {
        val everything = AccessibilityServiceInfo().apply {
            eventTypes = AccessibilityEvent.TYPES_ALL_MASK
            feedbackType = AccessibilityServiceInfo.FEEDBACK_SPOKEN
        }
        manager.setEnabledAccessibilityServiceList(listOf(everything))
        manager.setEnabled(true)
        manager.setTouchExplorationEnabled(true)
        // Compose tells of changes against what it has seen before, and takes its first look at the first change.
        for (view in views().filter { it.accessibilityNodeProvider != null }) {
            val delegate = ReflectionHelpers.getField<Any>(view.accessibilityDelegate, "mCompat")
            delegate.javaClass.methods.single { it.name.startsWith("onSemanticsChange") }.invoke(delegate)
        }
        pause()
    }

    /**
     * What is said by itself while something is done and right after it, in this order:
     * - "screen: Outbox" for a new screen, or a screen that is called something else now;
     * - "focus: Name" for what has got the focus, where the person goes on;
     * - "live: 2 of 6 digits entered" for what is said although the person is elsewhere.
     */
    fun told(act: () -> Unit): List<String> {
        pause()
        val before = manager.sentAccessibilityEvents.size
        // Otherwise all that follows would happen in no time, and Android would only be told how it ended.
        clock.autoAdvance = false
        try {
            act()
            frames()
        } finally {
            clock.autoAdvance = true
        }
        pause()
        val told = manager.sentAccessibilityEvents.drop(before).mapNotNull(::said)
        return told.filterIndexed { i, line -> i == 0 || told[i - 1] != line }
    }

    /**
     * Every stop on the way through the window in front, from one thing to the next, as TalkBack makes them: the words,
     * then what it is and how it stands, such as "Yes, RadioButton, not checked". What cannot be told from anything
     * else is "(no words)".
     */
    fun screen(): List<String> {
        pause()
        val provider = provider()
        val found = everything(provider)
        val next = found.mapValues { (id, node) ->
            provider.addExtraDataToAccessibilityNodeInfo(id, node.info, NEXT, null)
            node.info.extras.getInt(NEXT, NOTHING).takeIf { it in found }
        }
        val order = mutableListOf<Int>()
        for (start in found.keys - next.values.filterNotNull().toSet()) {
            generateSequence(start) { next[it] }.takeWhile { it !in order }.forEach(order::add)
        }
        return order.map(found::getValue)
            // What says nothing itself and consists of other things is passed over.
            .filter { it.isStop && it.info.isVisibleToUser && (it.children.isEmpty() || it.words().isNotEmpty()) }
            .map { it.words().ifEmpty { "(no words)" } }
    }

    /** Does with something that has these [words] what a screen reader does: an action of AccessibilityNodeInfo. */
    fun act(words: String, action: Int) {
        pause()
        val provider = provider()
        val able = everything(provider).filterValues { node -> node.info.actionList.any { it.id == action } }
        val id = able.entries.first { (_, node) -> words in node.words() }.key
        check(provider.performAction(id, action, null)) { "\"$words\" does not do that." }
        pause()
    }

    private fun provider() =
        views().last { it.isShown && it.accessibilityNodeProvider != null }.accessibilityNodeProvider

    /** Every element of a window by its number. */
    private fun everything(provider: AccessibilityNodeProvider): Map<Int, Heard> = buildMap {
        fun look(id: Int) {
            val node = provider.at(id) ?: return
            put(id, node)
            node.children.forEach(::look)
        }
        look(AccessibilityNodeProvider.HOST_VIEW_ID)
    }

    /** Compose collects changes for a tenth of a second before it tells Android of them. */
    private fun pause() {
        rest()
        frames()
        rest()
    }

    private fun frames() = repeat(PAUSE_FRAMES) {
        clock.advanceTimeByFrame()
        shadowOf(Looper.getMainLooper()).idleFor(Duration.ofMillis(FRAME))
    }

    private fun said(event: AccessibilityEvent): String? {
        val isPane = event.contentChangeTypes and PANES != 0
        return when {
            event.eventType == AccessibilityEvent.TYPE_WINDOW_STATE_CHANGED ->
                if (isPane) "screen: ${event.text.joinToString(" ")}" else null

            event.eventType == AccessibilityEvent.TYPE_VIEW_FOCUSED -> heard(event)?.let { "focus: ${it.words()}" }

            event.eventType == AccessibilityEvent.TYPE_WINDOW_CONTENT_CHANGED ->
                heard(event)?.takeIf { it.info.liveRegion != View.ACCESSIBILITY_LIVE_REGION_NONE }?.words()
                    ?.takeIf(String::isNotEmpty)?.let { "live: $it" }

            else -> null
        }
    }

    /** The element that an event is about, if a screen reader can find it. */
    private fun heard(event: AccessibilityEvent): Heard? {
        val source = AccessibilityRecord::class.java.getDeclaredField("mSourceNodeId").run {
            isAccessible = true
            getLong(event)
        }
        val host = source.toInt()
        val view = views().find { ReflectionHelpers.callInstanceMethod<Int>(it, "getAccessibilityViewId") == host }
        return view?.accessibilityNodeProvider?.at((source shr 32).toInt())
    }

    private fun views() = WindowInspector.getGlobalWindowViews().flatMap(::andBelow)

    private fun andBelow(view: View): List<View> = listOf(view) +
        if (view is ViewGroup) (0 until view.childCount).flatMap { andBelow(view.getChildAt(it)) } else emptyList()

    private companion object {
        const val PANES = AccessibilityEvent.CONTENT_CHANGE_TYPE_PANE_APPEARED or
            AccessibilityEvent.CONTENT_CHANGE_TYPE_PANE_TITLE
        const val PAUSE_FRAMES = 40
        const val FRAME = 16L

        /** Under this Compose tells tests which element comes after another one. */
        const val NEXT = "android.view.accessibility.extra.EXTRA_DATA_TEST_TRAVERSALBEFORE_VAL"
        const val NOTHING = -1
    }
}

private fun AccessibilityNodeProvider.at(id: Int) = createAccessibilityNodeInfo(id)?.let { Heard(it, this) }

/** One element as Android's own screen reader says it. */
private class Heard(val info: AccessibilityNodeInfo, private val provider: AccessibilityNodeProvider) {
    val children: List<Int> get() = (0 until info.childCount).map {
        val id =
            ReflectionHelpers.callInstanceMethod<Long>(info, "getChildId", ClassParameter.from(Int::class.java, it))
        (id shr 32).toInt()
    }

    /** It is a stop of its own on the way through the screen, and not a part of what it stands in. */
    val isStop get() = info.isScreenReaderFocusable || info.isClickable || info.isFocusable

    /** A description stands for everything below; other words are followed by those that belong to them. */
    fun words(): String {
        val own = info.contentDescription ?: info.text
        val below = if (info.contentDescription.isNullOrEmpty()) children.mapNotNull(provider::at) else emptyList()
        return (listOf(info.error, info.hintText, own) + kind() + below.filterNot(Heard::isStop).map(Heard::words))
            .filterNot(CharSequence?::isNullOrEmpty).joinToString(", ")
    }

    @Suppress("DEPRECATION") // What came in its place is not in every Android that the app runs on.
    private fun kind(): List<CharSequence?> = listOf(
        (info.extras.getCharSequence(ROLE) ?: info.className?.toString()?.substringAfterLast('.'))
            ?.takeIf { it.toString() !in listOf("View", "TextView") },
        "heading".takeIf { info.isHeading },
        AccessibilityNodeInfoCompat.wrap(info).stateDescription
            ?: (if (info.isChecked) "checked" else "not checked").takeIf { info.isCheckable },
        "selected".takeIf { info.isSelected },
        "disabled".takeIf { !info.isEnabled }
    )

    private companion object {
        const val ROLE = "AccessibilityNodeInfo.roleDescription"
    }
}
