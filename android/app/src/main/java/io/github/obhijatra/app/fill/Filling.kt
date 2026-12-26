// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

package io.github.obhijatra.app.fill

import io.github.obhijatra.app.engine.api.AnswerFile
import io.github.obhijatra.app.engine.api.Draft
import io.github.obhijatra.app.engine.api.FinishedRecord
import io.github.obhijatra.app.engine.api.FormDefinition
import io.github.obhijatra.app.engine.api.FormEngine
import io.github.obhijatra.app.feature.formentry.FillHost
import io.github.obhijatra.app.feature.formentry.HostProblem
import io.github.obhijatra.app.feature.formentry.NewFile
import io.github.obhijatra.app.sync.device.DeviceError
import io.github.obhijatra.app.sync.device.SyncEngine
import io.github.obhijatra.app.sync.device.deviceCode
import io.github.obhijatra.app.sync.device.vault.Answers
import io.github.obhijatra.app.sync.device.vault.NewDraft
import java.io.FilterInputStream
import java.io.InputStream
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext

/** What must stay as it is as long as a form is open: the draft, and the version of the form. */
internal class Held : AutoCloseable {
    private val all = mutableListOf<AutoCloseable>()

    fun <T : AutoCloseable> add(one: T): T = one.also { all += it }

    override fun close() {
        all.forEach(AutoCloseable::close)
        all.clear()
    }
}

/**
 * One record on its way from the first answer to the outbox. The form screens draw everything and say when to keep
 * what; this puts it into the encrypted store.
 *
 * No answer and no photo may be lost, whenever the app dies, the disk is full or the store locks. So everything has
 * its order, and each step leaves a whole record behind:
 *
 * - **An answer** is stored a moment after it was given. The first one makes the draft. [Visits] is told before, so
 *   that the person finds the draft in the place where they began it.
 * - **A file**, such as a photo:
 *   1. The draft is stored with a note: this file is on its way, for that question ([Place.arriving]).
 *   2. The file goes into the store, encrypted piece by piece. A part of a file counts for nothing and is swept up.
 *   3. The draft is stored with the answer that names the file, and without the note.
 *   4. The file that the answer named before is deleted.
 *
 *   When the app dies between 2 and 3, the note leads the file to its question as soon as the draft is opened. A
 *   photo that cannot be stored stays in the memory of the form screens, which do not let go of it unasked.
 * - **Finishing** has steps of its own: see [Finishing].
 *
 * Whoever locks the app waits until the form has stored everything (`Vault.beforeLock`, in [FillHolder]).
 *
 * All of it is called on the main thread; the store does its work elsewhere.
 */
internal class Filling private constructor(
    private val engine: SyncEngine,
    private val host: FormsHost,
    private val visits: Visits,
    val plan: Plan,
    val definition: FormDefinition,
    private val held: Held
) : FillHost,
    AutoCloseable {
    private val vault = engine.vault
    private val files = StoredFiles(vault, plan.version) { record ?: plan.corrects }
    private val texts = textsOf(definition)
    private val writing = Mutex()
    private val finishing = Finishing(engine)

    /** The draft, once there is one. */
    private var record = plan.record

    /** Nothing may be written any more: the draft was thrown away or has become a finished record. */
    private var isOver = false

    override var maxFileBytes: Long = FillHost.MOST_FILE_BYTES
        private set

    // ---- Answers ----

    override suspend fun saveDraft(draft: Draft): Unit = writing.withLock {
        orSay {
            store(draft)
            val language = draft.language
            if (language != null) vault.setLanguageFor(plan.form, language)
        }
    }

    /** Gives the ID of the draft. */
    private suspend fun store(draft: Draft, arriving: Arriving? = null): String {
        val facts = facts(draft.xml)
        val place = Place(draft.at, draft.language, arriving).asText()
        val answers = Answers(draft.xml, host.words().titleOf(facts), place)
        val known = record ?: return create(answers, facts.instance)
        finishing.settleOwn()
        vault.records.save(known, answers)
        return known
    }

    private suspend fun create(answers: Answers, instance: String): String {
        check(!isOver) { "This record is over." }
        visits.begins(instance)
        val id = vault.records.create(NewDraft(plan.form, plan.version, instance, answers, plan.corrects, plan.begun))
        record = id
        held.add(vault.records.hold(id))
        return id
    }

    private suspend fun facts(xml: String) = withContext(Dispatchers.Default) { RecordFacts.of(xml, texts) }

    // ---- Files ----

    override fun formFile(name: String): InputStream? = files.formFile(name)

    override suspend fun openFile(file: AnswerFile): InputStream? = files.openFile(file)

    override suspend fun keepFile(file: NewFile, draft: Draft): Long = writing.withLock {
        orSay {
            val id = store(draft, Arriving(file.name, file.type, file.question))
            withContext(Dispatchers.IO) { file.content() }.use {
                vault.files.add(id, file.name, file.type, Watched(it)).size
            }
        }
    }

    /** A long film takes a while; the app must not lock itself meanwhile because nobody touches the screen. */
    private inner class Watched(content: InputStream) : FilterInputStream(content) {
        override fun read(bytes: ByteArray, from: Int, most: Int): Int {
            engine.used()
            return super.read(bytes, from, most)
        }
    }

    override suspend fun dropFile(name: String) {
        try {
            files.find(name)?.let { vault.files.remove(listOf(it.id)) }
        } catch (_: DeviceError) {
            // The answers are safe, and finishing leaves out what they do not name.
        }
    }

    // ---- The end ----

    override suspend fun discard() = writing.withLock {
        orSay {
            record?.let { vault.records.discard(it) }
            isOver = true
            close()
        }
    }

    override suspend fun finish(record: FinishedRecord): Boolean = writing.withLock {
        orSay {
            val title = host.words().titleOf(facts(record.xml))
            // A form without a single answer has no draft yet.
            val id = this.record ?: create(Answers(record.xml, title), record.instanceId)
            finishing.finish(id, plan.form, record, title)
            isOver = true
            close()
            true
        }
    }

    override fun leave() = host.back()

    override fun answersOnScreen(shown: Boolean) = host.answersOnScreen(shown)

    /** Another screen may open the draft from now on. */
    override fun close() = held.close()

    /** What goes wrong reaches the person in the words for its code; a fault in this app says so honestly. */
    private suspend fun <T> orSay(work: suspend () -> T): T = try {
        work()
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        throw HostProblem(e.deviceCode.key, e)
    }

    companion object {
        /**
         * @param read a form that was read a moment ago for another record, and its version.
         * @throws DeviceError when this cannot be filled in now.
         */
        suspend fun open(
            engine: SyncEngine,
            host: FormsHost,
            visits: Visits,
            task: Task,
            forms: FormEngine,
            read: Filling? = null
        ): Filling {
            Finishing(engine).settleOld()
            val held = Held()
            val planner = Planner(engine, host.device(), held)
            val draft = when (task) {
                is Task.New -> null
                is Task.Draft -> task.record
                is Task.Correct -> planner.begun(task.record)
            }
            try {
                // First of all, so that nobody else can write to the draft while it is read.
                draft?.let { held.add(engine.vault.records.hold(it)) }
                val plan = if (draft != null) planner.draft(draft) else planner.begin(task)
                val last = engine.vault.library.setting(lastOf(plan.form)).takeIf { plan.isNew }
                val definition = read?.again(plan)?.also { it.setLastSaved(last) }
                    ?: forms.load(engine.vault, plan.version, StoredFiles(engine.vault, plan.version) { null }, last)
                return Filling(engine, host, visits, plan, definition, held).apply {
                    maxFileBytes = engine.vault.policy().maxFileBytes
                }
            } catch (e: Throwable) {
                held.close()
                throw e
            }
        }
    }

    /** Large lists are read once for many records, unless their rows may have changed since. */
    private suspend fun again(next: Plan): FormDefinition? = definition.takeIf {
        next.version == plan.version &&
            vault.library.version(plan.version)?.attachments?.none { it.list != null } == true
    }
}
