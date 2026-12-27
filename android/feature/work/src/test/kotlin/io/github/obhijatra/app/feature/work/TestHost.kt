// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import android.content.Context
import io.github.obhijatra.app.core.strings.Language
import io.github.obhijatra.app.sync.device.ServerFacts
import io.github.obhijatra.app.sync.device.SyncEngine
import io.github.obhijatra.app.sync.device.phone.NetworkFacts
import io.github.obhijatra.app.sync.device.phone.PhoneFault
import io.github.obhijatra.app.sync.device.session.MadeUpApp
import io.github.obhijatra.app.sync.device.vault.addFile
import io.github.obhijatra.app.sync.device.vault.madeUp
import io.github.obhijatra.app.sync.device.vault.newDraft
import java.io.Reader
import kotlin.coroutines.ContinuationInterceptor
import kotlin.time.Duration
import kotlin.time.Duration.Companion.hours
import kotlin.time.Duration.Companion.minutes
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.job
import kotlinx.coroutines.launch
import kotlinx.coroutines.plus
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withTimeoutOrNull
import org.junit.rules.TemporaryFolder
import org.robolectric.RuntimeEnvironment

/** Notes what the screens ask of the app around them. */
internal open class TestHost(private val app: MadeUpApp) : WorkHost {
    override val lasting: CoroutineScope = app.scope
    override val work = app.scope.coroutineContext[ContinuationInterceptor] as CoroutineDispatcher
    override val network: StateFlow<NetworkFacts> = app.phone.network.facts
    override val version = "0.1.0"
    override val looks = MutableStateFlow(Looks(Language.ENGLISH))

    override fun change(looks: Looks) {
        this.looks.value = looks
    }

    val gone = mutableListOf<WorkPlace>()
    val replaced = mutableListOf<WorkPlace>()
    var back = 0
    val said = mutableListOf<String>()
    var texts: () -> List<Reader> = { emptyList() }

    override fun go(place: WorkPlace, instead: Boolean) {
        (if (instead) replaced else gone) += place
    }

    override fun back() {
        back++
    }

    override fun say(text: Context.() -> String) {
        said += RuntimeEnvironment.getApplication().text()
    }

    override fun room() = Room(used = 1_000_000, free = app.phone.freeSpace())

    override suspend fun server() = ServerFacts(app.server.url, "7f3a91c4be20d5e8", "made-up-phone")

    override fun licences(): List<Reader> = texts()
}

/**
 * Somebody at work with a made-up app. As the real one would, it makes a [Desk] for them and takes everything away
 * again once their store is locked.
 */
internal class AtWork(val app: MadeUpApp, val engine: SyncEngine, val host: TestHost) {
    private val scope = app.scope + Job(app.scope.coroutineContext.job)
    val desk = Desk(app.session, engine, host, scope)
    val vault = engine.vault
    val server = app.server

    init {
        app.scope.launch {
            app.session.now.first { it.working !== engine }
            scope.cancel()
        }
    }

    /** The holder for a place that the person has gone to. [leave] ends all of them. */
    @Suppress("UNCHECKED_CAST")
    fun <T : WorkHolder> open(place: WorkPlace): T = hold(place) as T

    fun hold(place: WorkPlace): WorkHolder? = desk.hold(place, places)

    private var places = scope + Job(scope.coroutineContext.job)

    /** Goes on using the app, so that it does not lock by itself. */
    fun stay() = places.launch {
        while (true) {
            engine.used()
            delay(60_000)
        }
    }

    fun leave() {
        places.cancel()
        places = scope + Job(scope.coroutineContext.job)
    }

    /** Keeps an eye on this, as a screen does, until the place is left. */
    fun <T> watch(state: StateFlow<T>): List<T> = mutableListOf<T>().also { seen ->
        places.launch { state.collect { seen += it } }
    }
}

/** The settings of a form that sends when it is told to, and keeps no copy of what was sent. */
internal const val KEEPS_NOTHING = """{"settings":{"auto_send":false,"keep_sent_days":0,"allow_edit_sent":true}}"""

/** Sends everything while the person goes on using the app, and clears away what need not be kept any more. */
internal suspend fun AtWork.sendAndClear() {
    val using = stay()
    engine.sendNow()
    // Copies are looked through once an hour.
    delay(1.hours)
    engine.sendNow()
    using.cancel()
}

/** Finishes a record of the form that [atWork] has given, with a photo of so many bytes if there is to be one. */
internal suspend fun AtWork.finish(
    title: String,
    photo: Int = 0,
    form: String = "form-1",
    corrects: String? = null
): String {
    val record = vault.newDraft(form, "$form-v1", title = title, corrects = corrects)
    if (photo > 0) vault.addFile(record, "photo.jpg", madeUp(photo))
    engine.finalise(record)
    return record
}

/** Nothing more can be written to the disk, or it can again. */
internal fun AtWork.diskIsFull(full: Boolean) {
    app.phone.databases.fault = { sql ->
        if (full &&
            listOf("INSERT", "UPDATE", "DELETE").any(sql::startsWith)
        ) {
            throw PhoneFault(PhoneFault.Code.STORAGE_FULL)
        }
    }
}

/** The office decides about a record that it has, and the phone hears of it. */
internal suspend fun AtWork.review(record: String, state: String, change: String = "{}") {
    server.review(vault.records.open(record).summary.instance, state, change)
    engine.sendNow()
}

/** What this says once it is as somebody would expect, which has to be soon by the clock of the test. */
internal suspend fun <T> StateFlow<T>.until(time: Duration = 5.minutes, what: (T) -> Boolean): T {
    val before = value
    return checkNotNull(withTimeoutOrNull(time) { first { what(it) } }) { "still $value, and $before before" }
}

/** What was read, as soon as it is as somebody would expect. */
internal suspend fun <T> StateFlow<Loaded<T>>.here(time: Duration = 5.minutes, what: (T) -> Boolean = { true }): T =
    until(time) { state -> state.orNull()?.let(what) == true }.orNull()!!

/** Joins a made-up server that [server] has prepared, and lets the person work. */
internal fun atWork(folder: TemporaryFolder, office: MadeUpApp.() -> Unit = {}, test: suspend AtWork.() -> Unit) =
    runTest(timeout = 2.minutes) { inApp(folder) { work(office).test() } }

private suspend fun TestScope.inApp(folder: TemporaryFolder, test: suspend MadeUpApp.() -> Unit) {
    val app = MadeUpApp(folder.root, testScheduler)
    try {
        app.test()
    } finally {
        app.scope.cancel()
    }
}

/** Somebody joins once the [office] has done its part, and begins to work. */
internal suspend fun MadeUpApp.work(office: MadeUpApp.() -> Unit = {}, host: TestHost = TestHost(this)): AtWork {
    office()
    return AtWork(this, join(), host)
}
