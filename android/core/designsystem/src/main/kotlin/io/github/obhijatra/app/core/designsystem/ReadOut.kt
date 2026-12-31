// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.core.designsystem

import android.content.Context
import android.view.accessibility.AccessibilityManager
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.relocation.BringIntoViewRequester
import androidx.compose.foundation.relocation.bringIntoViewRequester
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.focus.FocusManager
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.AnnotatedString
import androidx.compose.ui.text.SpanStyle
import androidx.compose.ui.text.intl.LocaleList
import androidx.compose.ui.unit.dp
import io.github.obhijatra.app.core.strings.Language
import io.github.obhijatra.app.core.strings.words
import kotlinx.coroutines.delay

/** Somebody hears the app: a finger on the screen reads out what is under it. */
fun isReadOut(context: Context): Boolean =
    context.getSystemService(AccessibilityManager::class.java)?.isTouchExplorationEnabled == true

/**
 * Words that are not in the language of the app, so marked that a screen reader takes the right voice for them. The
 * language of all other words Android knows by itself.
 */
fun String.spokenIn(language: Language): AnnotatedString =
    AnnotatedString(this, SpanStyle(localeList = LocaleList(language.tag)))

/** The name of a language in itself: "বাংলা". */
@Composable
fun ownName(language: Language): AnnotatedString = words(language.ownName).spokenIn(language)

/**
 * Reads out what others see happen: a list that became shorter, or an answer that has come. Nothing is said while
 * [words] is empty, and the same words are not said again.
 */
@Composable
fun DsSaid(words: String, modifier: Modifier = Modifier) {
    val context = LocalContext.current
    val place = remember { BringIntoViewRequester() }
    var said by remember { mutableStateOf("") }
    LaunchedEffect(words) {
        // What is not on the screen Android does not read out, nor what comes onto it with its words already there.
        if (words.isNotEmpty() && isReadOut(context)) place.bringIntoView()
        said = words
        // By then it has been read out. Who goes through the screen later is not to come across it once more.
        delay(SAID_MS)
        said = ""
    }
    // Android is not given what has no size.
    Box(modifier.size(1.dp).bringIntoViewRequester(place)) {
        if (said.isEmpty()) return@Box
        // New each time: something new is always told, and a change only if Android had seen how it was before.
        key(said) {
            Box(
                Modifier.fillMaxSize().semantics {
                    liveRegion = LiveRegionMode.Polite
                    contentDescription = said
                }
            )
        }
    }
}

/**
 * Before the focus is sent to words that are to be read out. A screen reader says nothing of a focus that was there
 * already, nor of one that comes together with its page, as if the button did not work. Others keep the focus, because
 * with it the phone's keyboard would close and open again.
 */
suspend fun FocusManager.leaveToBeHeard(context: Context) {
    if (!isReadOut(context)) return
    clearFocus()
    delay(HEARD_MS)
}

/**
 * Compose tells Android ten times a second what has changed. What is undone in between is never heard of, and what is
 * new is only told of as it stands by then. On a slow phone this takes a little longer.
 */
private const val HEARD_MS = 150L

private const val SAID_MS = 5_000L
