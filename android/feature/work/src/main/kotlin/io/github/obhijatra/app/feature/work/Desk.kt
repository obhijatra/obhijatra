// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.feature.work

import io.github.obhijatra.app.sync.device.Session
import io.github.obhijatra.app.sync.device.SyncEngine
import io.github.obhijatra.app.sync.device.sync.ItemKind
import io.github.obhijatra.app.sync.device.sync.Policy
import io.github.obhijatra.app.sync.device.vault.FormSummary
import io.github.obhijatra.app.sync.device.vault.KeyQuestion as Asked
import io.github.obhijatra.app.sync.device.vault.Library
import io.github.obhijatra.app.sync.device.vault.RecordSummary
import io.github.obhijatra.app.sync.device.vault.Topic
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.StateFlow

/**
 * What the screens of the person who is working have in common: what several of them show is read once, and what
 * somebody has set off goes on when they go to another screen.
 *
 * The app makes a new one whenever `Session.now` names an [engine] that is working, and ends its [scope] when that is
 * over. Nothing of the person is left in it once their store is locked.
 */
class Desk(
    internal val session: Session,
    internal val engine: SyncEngine,
    internal val host: WorkHost,
    internal val scope: CoroutineScope
) {
    internal val vault = engine.vault
    internal val errands = Errands(host.lasting)

    /** Everything that was begun or finished. With many records this takes a while, and most screens need it. */
    internal val records = live(scope, Topic.RECORDS, Topic.OUTBOX, Topic.FORMS) {
        // Asked first: a record that is finished meanwhile must not count as one that nobody can open here.
        val waiting = engine.state.value.progress.keys
        val all = vault.records.list(*RecordSummary.State.entries.toTypedArray())
        RecordsHere(all, waiting - all.map { it.id }.toSet())
    }

    internal val forms = live(scope, Topic.FORMS, Topic.ROWS) { vault.library.read() }

    internal val rules = live(scope, Topic.SETTINGS, Topic.FORMS) {
        val swipe = vault.library.setting(SWIPE) == true.toString()
        Rules(vault.policy(), vault.pinTooShort(), vault.wifiOnly(), swipe)
    }

    /** How much room the app takes and how much is left, or null while nobody knows. */
    internal val room = glance<Room?>(scope, null) { host.room() }

    /** What the person left in stores from before they joined again. */
    internal val earlier = glance(scope, emptyList()) { session.device.earlier(vault.person) }

    internal val sending: StateFlow<Sending> =
        state(scope, Sending(), engine.state, rules.shown, host.network) { sync, rules, network ->
            val waitsForWifi = rules.orNull()?.run { wifiOnly || policy.wifiOnly } == true
            sync.shown(filesHeld = waitsForWifi && network.metered)
        }

    /** Shared by the four main screens, so that nothing begins anew when the person goes from one to another. */
    internal val frame = FrameHolder(this)

    /** Kept, because putting it together takes a while when there are many records. */
    internal val outbox by lazy(LazyThreadSafetyMode.NONE) { OutboxHolder(this) }

    /** The name of whoever is working. */
    internal val name: String get() = session.now.value.person?.name.orEmpty()
}

/**
 * Looked through once, where it was read: the first screen must not go through 10,000 records on the main thread.
 *
 * @property unseen the IDs of those that wait to be sent and that nobody can open here.
 */
internal class RecordsHere(val all: List<RecordSummary>, val unseen: Set<String>) {
    val byId: Map<String, RecordSummary> = all.associateBy { it.id }

    val drafts: List<RecordSummary> = all.filter { it.isDraft }

    /** The office asks the person to correct these. */
    val toCorrect: List<RecordSummary> = all.filter { it.review == TO_CORRECT && it.mayCorrect && !it.isDraft }

    /** A finished correction has taken its place. */
    fun isCorrected(record: RecordSummary): Boolean =
        byId[record.correctedBy].let { it != null && it.state != RecordSummary.State.DRAFT }
}

/**
 * @property told see [FormsPage.told].
 * @property projects their names by their ID.
 * @property lists some form uses a shared list.
 */
internal class FormsHere(
    val told: Boolean,
    val all: List<FormItem>,
    val projects: Map<String, String>,
    val lists: Boolean
) {
    private val names = all.associate { it.id to it.name }

    /** What the form with this ID is called; null when the person does not have it any more. */
    fun nameOf(form: String): FormName? = names[form]
}

/** What the office says about a record when the person should correct it. */
private const val TO_CORRECT = "has_issues"

/** What the organisation asks for, and what the person has set for themselves. */
internal data class Rules(val policy: Policy, val pinTooShort: Boolean, val wifiOnly: Boolean, val swipe: Boolean)

/** The setting that says whether swiping goes from question to question: "true" or "false". */
internal const val SWIPE = "swipe"

private suspend fun Library.read() = FormsHere(
    told = all(ItemKind.SITE).isNotEmpty(),
    all = forms().map { it.shown(this) },
    projects = all(ItemKind.PROJECT).associate { it.id to it.name },
    lists = all(ItemKind.LIST).isNotEmpty()
)

private suspend fun FormSummary.shown(library: Library): FormItem {
    // While a newer version is still on its way, the one before it is what the person fills in.
    val here = ready?.takeIf { it != item.versionId }?.let { library.version(it) } ?: item
    return FormItem(
        id = id,
        name = FormName(item.name, item.titles),
        project = item.project,
        version = here.version,
        open = item.state == "open",
        ready = ready != null,
        missing = missing,
        endToEnd = sealing.mode == E2EE,
        keys = KeyQuestion.of(question.name.lowercase()),
        hasKeys = sealing.keys.isNotEmpty() && question != Asked.FIRST
    )
}

internal const val E2EE = "e2ee"
