// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app

/**
 * Takes the message away from an error that ends the app: some libraries write into it what they could not read, which
 * may be an answer. Where it happened stays. This is what Android keeps about a crash and, for everything that runs in
 * coroutines, also what it writes into the phone's log. An error that goes out of a touch or another event of the main
 * thread is written there by Android itself before anybody is asked.
 */
internal fun keepWordsOutOfCrashes() {
    val android = Thread.getDefaultUncaughtExceptionHandler()
    if (android !is WithoutWords) Thread.setDefaultUncaughtExceptionHandler(WithoutWords(android))
}

private class WithoutWords(private val next: Thread.UncaughtExceptionHandler?) : Thread.UncaughtExceptionHandler {
    override fun uncaughtException(thread: Thread, error: Throwable) {
        next?.uncaughtException(thread, withoutWords(error))
    }
}

/** An error whose only words are the name of the class of the real one. */
internal class Crash(kind: String, cause: Throwable?) : RuntimeException(kind, cause)

internal fun withoutWords(error: Throwable, depth: Int = 0): Throwable {
    val cause = error.cause?.takeIf { it !== error && depth < DEEPEST }
    return Crash(error.javaClass.name, cause?.let { withoutWords(it, depth + 1) }).apply {
        stackTrace = error.stackTrace
    }
}

/** Causes can go round in a circle. */
private const val DEEPEST = 5
