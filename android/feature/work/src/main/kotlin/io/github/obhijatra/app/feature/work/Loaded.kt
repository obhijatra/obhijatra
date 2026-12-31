// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import io.github.obhijatra.app.core.designsystem.DsEmpty
import io.github.obhijatra.app.core.designsystem.DsIcons
import io.github.obhijatra.app.core.designsystem.DsLoading
import io.github.obhijatra.app.core.designsystem.DsNotice
import io.github.obhijatra.app.core.designsystem.Tone
import io.github.obhijatra.app.core.designsystem.tokens.DsTokens
import io.github.obhijatra.app.core.strings.R
import io.github.obhijatra.app.core.strings.errorWords
import io.github.obhijatra.app.core.strings.words
import kotlinx.coroutines.delay

/** Something that a screen reads from the store. */
sealed interface Loaded<out T> {
    data object Soon : Loaded<Nothing>

    /** @property code of the error, as `errorWords` knows it. */
    data class Failed(val code: String) : Loaded<Nothing>

    /** @property stale the code of why it could not be read again when it changed, or null. */
    data class Here<T>(val it: T, val stale: String? = null) : Loaded<T>
}

/** The code for what does not exist any more. */
internal const val NOT_FOUND = "not_found"

internal fun <T> Loaded<T>.orNull(): T? = (this as? Loaded.Here)?.it

/** What else can be said once this is here. */
internal inline fun <T, R> Loaded<T>.then(next: (T) -> Loaded<R>): Loaded<R> = when (this) {
    is Loaded.Here -> next(it).let { new -> if (stale != null && new is Loaded.Here) new.copy(stale = stale) else new }
    is Loaded.Failed -> this
    Loaded.Soon -> Loaded.Soon
}

internal inline fun <T, R> Loaded<T>.map(change: (T) -> R): Loaded<R> = then { Loaded.Here(change(it)) }

/** Both of them, once both are here. */
internal inline fun <A, B, R> both(a: Loaded<A>, b: Loaded<B>, join: (A, B) -> R): Loaded<R> =
    a.then { here -> b.map { join(here, it) } }

/** Shows [content] as soon as there is some, and until then why there is none. */
@Composable
internal fun <T> WhenHere(of: Loaded<T>, onRetry: () -> Unit, content: @Composable (T) -> Unit) {
    when (of) {
        is Loaded.Here -> content(of.it)

        is Loaded.Failed -> DsEmpty(
            words(R.string.common_load_failed),
            Modifier.pageWidth().padding(horizontal = DsTokens.spacePage),
            text = errorWords(of.code, triesAgain = false),
            icon = DsIcons.Error,
            // What is gone does not come back by asking again.
            action = words(R.string.common_try_again).takeIf { of.code != NOT_FOUND },
            onAction = onRetry
        )

        Loaded.Soon -> SlowOnly {
            DsLoading(words(R.string.common_loading), Modifier.pageWidth().padding(horizontal = DsTokens.spacePage))
        }
    }
}

/** Says above a page that it shows what was read [of] the store before, because reading it again went wrong. */
internal fun LazyListScope.stale(of: Loaded<*>, onRetry: () -> Unit) {
    val why = (of as? Loaded.Here)?.stale ?: return
    part("stale") {
        DsNotice(
            "${words(R.string.common_stale)} ${errorWords(why, triesAgain = false)}",
            tone = Tone.ERROR,
            action = words(R.string.common_try_again),
            onAction = onRetry
        )
    }
}

/** The store mostly answers at once: a sign that comes and goes in that time only flickers. */
@Composable
private fun SlowOnly(content: @Composable () -> Unit) {
    var slow by remember { mutableStateOf(false) }
    LaunchedEffect(Unit) {
        delay(300)
        slow = true
    }
    if (slow) content()
}
